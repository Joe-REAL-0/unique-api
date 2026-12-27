package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/songquanpeng/one-api/common/client"
	"github.com/songquanpeng/one-api/middleware"
	"github.com/songquanpeng/one-api/model"
	"github.com/songquanpeng/one-api/relay"
	"github.com/songquanpeng/one-api/relay/adaptor"
	"github.com/songquanpeng/one-api/relay/apitype"
	"github.com/songquanpeng/one-api/relay/channeltype"
	"github.com/songquanpeng/one-api/relay/meta"
	relaymodel "github.com/songquanpeng/one-api/relay/model"
)

const virtualProbeTimeout = 15 * time.Second

// Never forward credentials (including provider-specific headers) to redirects.
func noRedirectClient(base *http.Client) *http.Client {
	if base == nil {
		base = http.DefaultClient
	}
	return &http.Client{
		Transport: base.Transport,
		Timeout:   base.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

type providerProbe struct {
	c       *gin.Context
	meta    *meta.Meta
	adapter adaptor.Adaptor
	chat    *url.URL
	client  *http.Client
}

// Build a fresh request without the caller's messages, credentials or headers.
// Only fixed diagnostics and HTTP status codes may leave the probe boundary.
func newProviderProbe(ctx context.Context, ch *model.Channel, actual string) (*providerProbe, string) {
	if ch.Type <= channeltype.Unknown || ch.Type >= channeltype.Dummy {
		return nil, "invalid channel type"
	}
	switch channeltype.ToAPIType(ch.Type) {
	case apitype.OpenAI, apitype.Anthropic, apitype.Gemini, apitype.Ollama:
	default:
		return nil, "unsupported probe adapter"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "/v1/chat/completions", http.NoBody)
	if err != nil {
		return nil, "cannot initialize probe"
	}
	req.Header.Set("Content-Type", "application/json")
	c := &gin.Context{Request: req}
	middleware.SetupContextForSelectedChannel(c, ch, actual)
	m := meta.GetByContext(c)
	m.OriginModelName, m.ActualModelName, m.ForcedSystemPrompt = actual, actual, ""
	a := relay.GetAdaptor(m.APIType)
	if a == nil {
		return nil, "unsupported probe adapter"
	}
	a.Init(m)
	chat, err := a.GetRequestURL(m)
	if err != nil {
		return nil, "cannot build provider URL"
	}
	u, err := url.Parse(chat)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, "invalid upstream URL"
	}
	return &providerProbe{c, m, a, u, noRedirectClient(client.HTTPClient)}, ""
}

func (p *providerProbe) request(stage, method string, endpoint *url.URL, body io.Reader, dst any) string {
	req, err := http.NewRequestWithContext(p.c.Request.Context(), method, endpoint.String(), body)
	if err != nil || p.adapter.SetupRequestHeader(p.c, req, p.meta) != nil {
		return stage + ": cannot build request"
	}
	resp, err := p.client.Do(req)
	if err != nil {
		if e, ok := err.(net.Error); ok && e.Timeout() {
			return stage + ": timeout"
		}
		return stage + ": connection failed"
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Sprintf("%s: HTTP %d", stage, resp.StatusCode)
	}
	const maxBody = 2 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(data) > maxBody || json.Unmarshal(data, dst) != nil {
		return stage + ": invalid response"
	}
	return ""
}

func (p *providerProbe) listURL() *url.URL {
	u := *p.chat
	switch p.meta.APIType {
	case apitype.OpenAI:
		if p.meta.ChannelType == channeltype.Azure || !strings.HasSuffix(u.Path, "/chat/completions") {
			return nil
		}
		u.Path = strings.TrimSuffix(u.Path, "/chat/completions") + "/models"
	case apitype.Anthropic:
		u.Path = strings.TrimSuffix(u.Path, "/messages") + "/models"
	case apitype.Gemini:
		prefix, _, ok := strings.Cut(u.Path, "/models/")
		if !ok {
			return nil
		}
		u.Path = prefix + "/models"
	case apitype.Ollama:
		u.Path = strings.TrimSuffix(u.Path, "/chat") + "/tags"
	}
	return &u
}

// Stop early for candidate membership checks. Discovery visits every page,
// returning only model IDs in upstream order, never provider response objects.
func (p *providerProbe) list(target string) ([]string, string) {
	list := p.listURL()
	if list == nil {
		return nil, "unsupported model list"
	}
	query := list.Query()
	ids := make([]string, 0)
	seen := make(map[string]bool)
	for pageNumber := 0; pageNumber < 100; pageNumber++ {
		list.RawQuery = query.Encode()
		var page struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
			Models []struct {
				Name string `json:"name"`
			} `json:"models"`
			Error   any    `json:"error"`
			HasMore bool   `json:"has_more"`
			LastID  string `json:"last_id"`
			Next    string `json:"nextPageToken"`
		}
		if reason := p.request("model list", http.MethodGet, list, nil, &page); reason != "" {
			return nil, reason
		}
		if page.Error != nil || (page.Data == nil && page.Models == nil) {
			return nil, "invalid model list response"
		}
		add := func(id string) bool {
			if target != "" {
				return id == target
			}
			id = strings.TrimSpace(id)
			if id == "" || (p.meta.APIKey != "" && strings.Contains(id, p.meta.APIKey)) {
				return false
			}
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
			return false
		}
		for _, item := range page.Data {
			if add(item.ID) {
				return nil, ""
			}
		}
		for _, item := range page.Models {
			if add(strings.TrimPrefix(item.Name, "models/")) {
				return nil, ""
			}
		}
		switch {
		case page.Next != "" && page.Next != query.Get("pageToken"):
			query.Set("pageToken", page.Next)
		case page.HasMore && page.LastID != "" && page.LastID != query.Get("after_id") && page.LastID != query.Get("after"):
			if p.meta.APIType == apitype.Anthropic {
				query.Set("after_id", page.LastID)
			} else {
				query.Set("after", page.LastID)
			}
		case page.HasMore || page.Next != "":
			return nil, "invalid model list pagination"
		case target != "":
			return nil, "model absent from upstream list"
		default:
			return ids, ""
		}
	}
	return nil, "model list page limit exceeded"
}

func probeVirtualModel(ctx context.Context, ch *model.Channel, actual string) string {
	ctx, cancel := context.WithTimeout(ctx, virtualProbeTimeout)
	defer cancel()
	p, reason := newProviderProbe(ctx, ch, actual)
	if reason != "" {
		return reason
	}
	if _, reason := p.list(actual); reason != "" {
		return reason
	}
	port := p.chat.Port()
	if port == "" {
		port = p.chat.Scheme
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(p.chat.Hostname(), port))
	if err != nil {
		return "TCP connection failed"
	}
	_ = conn.Close()
	return p.ping()
}

func (p *providerProbe) ping() string {
	ping := &relaymodel.GeneralOpenAIRequest{Model: p.meta.ActualModelName, MaxTokens: 1, Messages: []relaymodel.Message{{Role: "user", Content: "ping"}}}
	converted, err := p.adapter.ConvertRequest(p.c, p.meta.Mode, ping)
	if err != nil {
		return "ping conversion failed"
	}
	body, err := json.Marshal(converted)
	if err != nil {
		return "ping encoding failed"
	}
	var reply struct {
		Error   any `json:"error"`
		Choices []struct {
			Message *struct{} `json:"message"`
		} `json:"choices"`
		Content    []struct{} `json:"content"`
		Candidates []struct{} `json:"candidates"`
		Message    *struct{}  `json:"message"`
	}
	if reason := p.request("ping", http.MethodPost, p.chat, bytes.NewReader(body), &reply); reason != "" {
		return reason
	}
	if reply.Error == nil {
		switch p.meta.APIType {
		case apitype.OpenAI:
			if len(reply.Choices) > 0 && reply.Choices[0].Message != nil {
				return ""
			}
		case apitype.Anthropic:
			if len(reply.Content) > 0 {
				return ""
			}
		case apitype.Gemini:
			if len(reply.Candidates) > 0 {
				return ""
			}
		case apitype.Ollama:
			if reply.Message != nil {
				return ""
			}
		}
	}
	return "invalid ping response"
}

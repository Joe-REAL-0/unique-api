package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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

// Build a fresh request: only cancellation, not the user's messages or headers,
// is shared with the relay. Resolve provider paths and credentials as in a real call.
func probeVirtualModel(ctx context.Context, ch *model.Channel, actual string) error {
	ctx, cancel := context.WithTimeout(ctx, virtualProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "/v1/chat/completions", http.NoBody)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	c := &gin.Context{Request: req}
	middleware.SetupContextForSelectedChannel(c, ch, actual)
	m := meta.GetByContext(c)
	m.OriginModelName, m.ActualModelName, m.ForcedSystemPrompt = actual, actual, ""
	a := relay.GetAdaptor(m.APIType)
	if a == nil {
		return errors.New("unsupported probe adapter")
	}
	a.Init(m)
	list, err := probeListURL(a, m)
	if err != nil {
		return err
	}
	if err := probeModelList(c, a, m, list); err != nil {
		return err
	}
	port := list.Port()
	if port == "" {
		port = list.Scheme
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(list.Hostname(), port))
	if err != nil {
		return err
	}
	_ = conn.Close()

	ping := &relaymodel.GeneralOpenAIRequest{Model: actual, MaxTokens: 1, Messages: []relaymodel.Message{{Role: "user", Content: "ping"}}}
	converted, err := a.ConvertRequest(c, m.Mode, ping)
	if err != nil {
		return err
	}
	body, err := json.Marshal(converted)
	if err != nil {
		return err
	}
	resp, err := a.DoRequest(c, m, bytes.NewReader(body))
	if err != nil {
		return errors.New("upstream ping failed")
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
	if err := decodeProbeResponse(resp, &reply); err != nil {
		return err
	}
	if reply.Error == nil {
		switch m.APIType {
		case apitype.OpenAI:
			if len(reply.Choices) > 0 && reply.Choices[0].Message != nil {
				return nil
			}
		case apitype.Anthropic:
			if len(reply.Content) > 0 {
				return nil
			}
		case apitype.Gemini:
			if len(reply.Candidates) > 0 {
				return nil
			}
		case apitype.Ollama:
			if reply.Message != nil {
				return nil
			}
		}
	}
	return errors.New("invalid ping response")
}

var errUnsupportedList = errors.New("unsupported model list")

func probeListURL(a adaptor.Adaptor, m *meta.Meta) (*url.URL, error) {
	switch m.APIType {
	case apitype.OpenAI, apitype.Anthropic, apitype.Gemini, apitype.Ollama:
	default:
		return nil, errUnsupportedList
	}
	chat, err := a.GetRequestURL(m)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(chat)
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("invalid upstream URL")
	}
	switch m.APIType {
	case apitype.OpenAI:
		if m.ChannelType == channeltype.Azure || !strings.HasSuffix(u.Path, "/chat/completions") {
			return nil, errUnsupportedList
		}
		u.Path = strings.TrimSuffix(u.Path, "/chat/completions") + "/models"
	case apitype.Anthropic:
		u.Path = strings.TrimSuffix(u.Path, "/messages") + "/models"
	case apitype.Gemini:
		prefix, _, ok := strings.Cut(u.Path, "/models/")
		if !ok {
			return nil, errors.New("invalid Gemini URL")
		}
		u.Path = prefix + "/models"
	case apitype.Ollama:
		u.Path = strings.TrimSuffix(u.Path, "/chat") + "/tags"
	}
	return u, nil
}

func probeModelList(c *gin.Context, a adaptor.Adaptor, m *meta.Meta, list *url.URL) error {
	query := list.Query()
	for {
		list.RawQuery = query.Encode()
		req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, list.String(), nil)
		if err != nil {
			return err
		}
		if err := a.SetupRequestHeader(c, req, m); err != nil {
			return err
		}
		resp, err := client.HTTPClient.Do(req)
		if err != nil {
			return errors.New("model list request failed")
		}
		var page struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
			Models []struct {
				Name string `json:"name"`
			} `json:"models"`
			HasMore bool   `json:"has_more"`
			LastID  string `json:"last_id"`
			Next    string `json:"nextPageToken"`
		}
		if err := decodeProbeResponse(resp, &page); err != nil {
			return err
		}
		for _, item := range page.Data {
			if item.ID == m.ActualModelName {
				return nil
			}
		}
		for _, item := range page.Models {
			if strings.TrimPrefix(item.Name, "models/") == m.ActualModelName {
				return nil
			}
		}
		switch {
		case page.Next != "" && page.Next != query.Get("pageToken"):
			query.Set("pageToken", page.Next)
		case page.HasMore && page.LastID != "" && page.LastID != query.Get("after_id") && page.LastID != query.Get("after"):
			if m.APIType == apitype.Anthropic {
				query.Set("after_id", page.LastID)
			} else {
				query.Set("after", page.LastID)
			}
		default:
			return errors.New("model absent from upstream list")
		}
	}
}

func decodeProbeResponse(resp *http.Response, dst any) error {
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.New("unsuccessful probe status")
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(dst)
}

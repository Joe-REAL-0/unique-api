package controller

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/songquanpeng/one-api/model"
	"github.com/songquanpeng/one-api/relay/channeltype"
)

func TestProviderProbe(t *testing.T) {
	for _, tc := range []struct {
		typ                                     int
		list, chat, header, key, page, response string
	}{
		{channeltype.OpenAI, "/v1/models", "/v1/chat/completions", "Authorization", "Bearer secret", `{"data":[{"id":"m"}]}`, `{"choices":[{"message":{}}]}`},
		{channeltype.OpenAICompatible, "/models", "/chat/completions", "Authorization", "Bearer secret", `{"data":[{"id":"m"}]}`, `{"choices":[{"message":{}}]}`},
		{channeltype.Anthropic, "/v1/models", "/v1/messages", "x-api-key", "secret", `{"data":[{"id":"m"}]}`, `{"content":[{}]}`},
		{channeltype.Gemini, "/v1/models", "/v1/models/m:generateContent", "x-goog-api-key", "secret", `{"models":[{"name":"models/m"}]}`, `{"candidates":[{}]}`},
		{channeltype.Ollama, "/api/tags", "/api/chat", "Authorization", "Bearer secret", `{"models":[{"name":"m"}]}`, `{"message":{}}`},
	} {
		t.Run(fmt.Sprint(tc.typ), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get(tc.header) != tc.key {
					t.Error("missing provider authentication")
				}
				switch {
				case r.Method == http.MethodGet && r.URL.Path == tc.list:
					fmt.Fprint(w, tc.page)
				case r.Method == http.MethodPost && r.URL.Path == tc.chat:
					fmt.Fprint(w, tc.response)
				default:
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer srv.Close()
			ch := &model.Channel{Type: tc.typ, BaseURL: &srv.URL, Key: "secret", Config: `{"api_version":"v1"}`}
			if reason := probeVirtualModel(context.Background(), ch, "m"); reason != "" {
				t.Fatal(reason)
			}
		})
	}
}

func TestDiscoveryAndProbeBoundaries(t *testing.T) {
	var pings atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if r.URL.Query().Get("after") == "a" {
				fmt.Fprint(w, `{"data":[{"id":"a"},{"id":"b"},{"id":"secret"}]}`)
			} else {
				fmt.Fprint(w, `{"data":[{"id":"a"}],"has_more":true,"last_id":"a"}`)
			}
		case http.MethodPost:
			pings.Add(1)
			http.Error(w, "rejected secret", http.StatusUnauthorized)
		}
	}))
	defer srv.Close()
	ch := &model.Channel{Type: channeltype.OpenAI, Key: "secret", BaseURL: &srv.URL}
	ctx := context.Background()
	p, reason := newProviderProbe(ctx, ch, "a")
	if reason != "" {
		t.Fatal(reason)
	}
	ids, reason := p.list("")
	if reason != "" || strings.Join(ids, ",") != "a,b" {
		t.Fatalf("discovery returned %v: %s", ids, reason)
	}
	if reason := probeVirtualModel(ctx, ch, "absent"); reason != "model absent from upstream list" || pings.Load() != 0 {
		t.Fatalf("discovery or absent model triggered ping: %s", reason)
	}
	if reason := probeVirtualModel(ctx, ch, "b"); reason != "ping: HTTP 401" || pings.Load() != 1 {
		t.Fatalf("incorrect diagnostic: %s", reason)
	}
}

func TestProbeDoesNotRedirectCredentials(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/unexpected" {
			t.Error("followed redirect")
		}
		http.Redirect(w, r, "/unexpected", http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	ch := &model.Channel{Type: channeltype.Anthropic, Key: "secret", BaseURL: &srv.URL}
	if reason := probeVirtualModel(context.Background(), ch, "m"); reason != "model list: HTTP 307" {
		t.Fatalf("unexpected result: %s", reason)
	}
}

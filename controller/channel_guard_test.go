package controller

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/songquanpeng/one-api/model"
)

func TestChannelAgentWriteBoundary(t *testing.T) {
	for _, tc := range []struct {
		scope string
		body string
		allowed bool
	}{
		{"write", `{"id":5,"priority":0}`, true},
		{"write", `{"id":5,"status":1}`, false},
		{"write", `{"id":5,"status":2}`, false},
		{"dangerous", `{"id":5,"status":2}`, true},
		{"dangerous", `{"id":5,"type":1}`, false},
		{"dangerous", `{"id":5,"base_url":"https://example.org"}`, false},
		{"dangerous", `{"id":5,"base_url":""}`, false},
		{"dangerous", `{"id":5,"config":"{}"}`, false},
		{"dangerous", `{"id":5,"models":"a"} {}`, false},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Set("agent_scope", tc.scope)
		c.Request = httptest.NewRequest("PUT", "/api/channel/", strings.NewReader(tc.body))
		if got := bindChannel(c, false); (got != nil) != tc.allowed {
			t.Errorf("unexpected permission for %s %s", tc.scope, tc.body)
		}
	}
}

func TestChannelAgentProjection(t *testing.T) {
	secret := "private-value"
	ch := &model.Channel{Id: 7, Key: secret, BaseURL: &secret, Config: secret, Other: &secret, SystemPrompt: &secret}
	data, err := json.Marshal(agentChannel(ch))
	if err != nil || strings.Contains(string(data), secret) || !strings.Contains(string(data), `"id":7`) {
		t.Fatal("unsafe channel projection")
	}
}

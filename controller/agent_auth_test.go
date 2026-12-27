package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/songquanpeng/one-api/common/config"
	"github.com/songquanpeng/one-api/middleware"
	"github.com/songquanpeng/one-api/model"
)

func TestAgentOptionsAndLogFilters(t *testing.T) {
	t.Setenv("UAPI_AGENT_READ_TOKEN", "agent-reader")
	t.Setenv("UAPI_AGENT_PROBE_TOKEN", "")
	t.Setenv("UAPI_AGENT_WRITE_TOKEN", "agent-writer")
	t.Setenv("UAPI_AGENT_DANGEROUS_TOKEN", "agent-dangerous")
	old := config.OptionMap
	t.Cleanup(func() { config.OptionMap = old })
	config.OptionMap = map[string]string{
		"RetryTimes": "3", "SMTPToken": "hidden", "VirtualModels": "hidden", "TurnstileSecretKey": "hidden", "FutureSetting": "hidden",
	}
	router := gin.New()
	router.Use(middleware.AgentAuth())
	router.GET("/api/option/", middleware.RootAuth(), GetOptions)
	router.PUT("/api/option/", middleware.RootAuth(), UpdateOption)
	router.GET("/api/log/", middleware.AdminAuth(), GetAllLogs)
	router.GET("/api/log/stat", middleware.AdminAuth(), GetLogsStat)
	for _, tc := range []struct {
		method, url, token, body string
		status                   int
	}{
		{"GET", "/api/option/", "agent-reader", "", http.StatusOK},
		{"PUT", "/api/option/", "agent-writer", `{"key":"RetryTimes","value":"2"}`, http.StatusForbidden},
		{"PUT", "/api/option/", "agent-dangerous", `{"key":"VirtualModels","value":"{}"}`, http.StatusForbidden},
		{"PUT", "/api/option/", "agent-dangerous", `{"key":"TurnstileSecretKey","value":"test"}`, http.StatusForbidden},
		{"PUT", "/api/option/", "agent-dangerous", `{"key":"RetryTimes","value":"20"}`, http.StatusBadRequest},
		{"GET", "/api/log/?username=someone", "agent-reader", "", http.StatusForbidden},
		{"GET", "/api/log/stat?token_name=name", "agent-dangerous", "", http.StatusForbidden},
	} {
		req := httptest.NewRequest(tc.method, tc.url, strings.NewReader(tc.body))
		req.Header.Set("Authorization", "Bearer "+tc.token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != tc.status || strings.Contains(rec.Body.String(), "hidden") {
			t.Errorf("%s %s got %d: %s", tc.method, tc.url, rec.Code, rec.Body)
		}
		if tc.status == http.StatusOK && !strings.Contains(rec.Body.String(), "RetryTimes") {
			t.Error("missing safe option")
		}
	}
}

func TestAgentLogProjection(t *testing.T) {
	logs := []*model.Log{{Id: 123, UserId: 12, Content: "private", Username: "private", TokenName: "private", ModelName: "demo"}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if _, ok := logResponse(c, logs).([]*model.Log); !ok {
		t.Fatal("admin log response changed")
	}
	c.Set("agent_scope", "dangerous")
	data, err := json.Marshal(logResponse(c, logs))
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"content", "user_id", "token_name", "username", "private"} {
		if strings.Contains(string(data), field) {
			t.Errorf("log response exposed %s", field)
		}
	}
	if !strings.Contains(string(data), `"model_name":"demo"`) || !strings.Contains(string(data), `"id":123`) {
		t.Error("missing safe log fields")
	}
}

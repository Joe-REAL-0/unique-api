package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/songquanpeng/one-api/common/config"
	"github.com/songquanpeng/one-api/common/ctxkey"
	"github.com/songquanpeng/one-api/model"
)

func configureAgentTokens(t *testing.T) {
	t.Helper()
	old := config.GetAPIToken()
	t.Cleanup(func() { config.SetAPIToken(old) })
	config.SetAPIToken("sk-test-admin-42")
	for _, name := range []string{"read", "probe", "write", "dangerous"} {
		t.Setenv("UAPI_AGENT_"+strings.ToUpper(name)+"_TOKEN", "sk-test-"+name)
	}
}

func TestAgentRoutePermissions(t *testing.T) {
	configureAgentTokens(t)
	router := gin.New()
	api := router.Group("/api", AgentAuth())
	for _, route := range []struct {
		method, path string
		level        agentLevel
	}{
		{"GET", "/api/status", agentRead},
		{"GET", "/api/models", agentRead},
		{"GET", "/api/channel/", agentRead},
		{"GET", "/api/channel/:id", agentRead},
		{"GET", "/api/channel/search", agentRead},
		{"GET", "/api/channel/models", agentRead},
		{"GET", "/api/log/", agentRead},
		{"GET", "/api/log/stat", agentRead},
		{"GET", "/api/option/", agentRead},
		{"GET", "/api/virtual-model/", agentRead},
		{"GET", "/v1/models", agentRead},
		{"GET", "/api/channel/update_balance/:id", agentProbe},
		{"POST", "/api/channel/probe/:id", agentProbe},
		{"POST", "/api/channel/discover/:id", agentProbe},
		{"POST", "/api/virtual-model/probe", agentProbe},
		{"POST", "/v1/chat/completions", agentProbe},
		{"POST", "/api/channel/", agentWrite},
		{"PUT", "/api/channel/", agentWrite},
		{"PUT", "/api/virtual-model/", agentWrite},
		{"DELETE", "/api/channel/:id", agentDangerous},
		{"PUT", "/api/option/", agentDangerous},
		{"GET", "/api/channel/test", noAgent},
		{"GET", "/api/channel/test/:id", noAgent},
		{"GET", "/api/channel/update_balance", noAgent},
		{"DELETE", "/api/channel/disabled", noAgent},
		{"DELETE", "/api/log/", noAgent},
		{"GET", "/api/log/search", noAgent},
		{"GET", "/api/user/dashboard", noAgent},
		{"POST", "/api/auth/verify", noAgent},
		{"POST", "/v1/oneapi/proxy/:channelid/*target", noAgent},
		{"POST", "/v1/embeddings", noAgent},
		{"GET", "/dashboard/billing/usage", noAgent},
	} {
		endpoint := func(c *gin.Context) {
			if c.GetInt(ctxkey.Role) == model.RoleRootUser {
				t.Error("agent has root role")
			}
			if c.FullPath() == "/v1/chat/completions" && c.GetString(ctxkey.RequestModel) != "demo" {
				t.Error("agent request model missing")
			}
			c.String(http.StatusOK, AgentScope(c))
		}
		switch route.path {
		case "/api/status", "/api/auth/verify":
			api.Handle(route.method, strings.TrimPrefix(route.path, "/api"), endpoint)
		default:
			if strings.HasPrefix(route.path, "/api/") {
				api.Handle(route.method, strings.TrimPrefix(route.path, "/api"), AdminAuth(), endpoint)
			} else {
				router.Handle(route.method, route.path, TokenAuth(), endpoint)
			}
		}
		url := strings.NewReplacer(":id", "13", ":channelid", "13", "*target", "chat").Replace(route.path)
		for level := agentRead; level <= agentDangerous; level++ {
			scope := agentCredentials[level].scope
			req := httptest.NewRequest(route.method, url, strings.NewReader(`{"model":"demo"}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer sk-test-"+scope)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			want := http.StatusForbidden
			if route.level != noAgent && level >= route.level {
				want = http.StatusOK
			}
			if rec.Code != want || (want == http.StatusOK && rec.Body.String() != scope) {
				t.Errorf("%s %s %s: got %d %q, want %d", scope, route.method, url, rec.Code, rec.Body, want)
			}
		}
	}
}

func TestAgentCannotBorrowSessionOrSelectRelayChannel(t *testing.T) {
	configureAgentTokens(t)
	router := gin.New()
	router.Use(sessions.Sessions("auth", cookie.NewStore([]byte("test-session-secret"))))
	router.Use(func(c *gin.Context) {
		sessions.Default(c).Set(model.SingleTokenSessionKey, "test-admin-42")
	})
	router.PUT("/api/option/", RootAuth(), func(c *gin.Context) { c.String(200, "updated") })
	router.POST("/v1/chat/completions", TokenAuth(), func(c *gin.Context) {
		c.String(200, "relay:"+c.GetString(ctxkey.SpecificChannelId))
	})
	for _, tc := range []struct {
		method, url, token, expected string
	}{
		{"PUT", "/api/option/", "", "updated"},
		{"PUT", "/api/option/", "Bearer sk-test-admin-42", "updated"},
		{"PUT", "/api/option/", "Bearer sk-test-read", ""},
		{"PUT", "/api/option/", "Bearer sk-test-read-9", ""},
		{"PUT", "/api/option/", "Bearer sk-test", ""},
		{"POST", "/v1/chat/completions", "Bearer sk-test-read-9", ""},
		{"POST", "/v1/chat/completions", "Bearer sk-test-probe-9", ""},
		{"POST", "/v1/chat/completions", "Bearer sk-test-probe", "relay:"},
		{"POST", "/v1/chat/completions", "Bearer sk-test-admin-42", "relay:"},
		{"POST", "/v1/chat/completions", "Bearer sk-test-admin-42-9", "relay:9"},
	} {
		req := httptest.NewRequest(tc.method, tc.url, strings.NewReader(`{"model":"demo"}`))
		req.Header.Set("Content-Type", "application/json")
		if tc.token != "" {
			req.Header.Set("Authorization", tc.token)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		body := rec.Body.String()
		if tc.expected != "" && body != tc.expected || tc.expected == "" && (body == "updated" || strings.HasPrefix(body, "relay:")) {
			t.Errorf("%s %s: unexpected result %q", tc.url, tc.token, body)
		}
	}
}

func TestAgentCredentialCollisions(t *testing.T) {
	configureAgentTokens(t)
	if got := AdminSessionToken("Bearer sk-test-admin-42"); got != "test-admin-42" {
		t.Fatal("full admin credential rejected")
	}
	for _, value := range []string{"", "test", "sk-test-probe", "test-admin-42-3"} {
		if AdminSessionToken(value) != "" {
			t.Fatal("accepted invalid admin credential")
		}
	}
	t.Setenv("UAPI_AGENT_READ_TOKEN", "test-admin-42")
	t.Setenv("UAPI_AGENT_WRITE_TOKEN", "sk-test-admin-42")
	if AdminSessionToken("test-admin-42") != "" || agentTokenLevel("test-admin-42") != agentRead {
		t.Fatal("duplicate credential must receive only least privilege")
	}
}

package middleware

import (
	"crypto/subtle"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/songquanpeng/one-api/common/ctxkey"
	"github.com/songquanpeng/one-api/model"
)

const agentScopeKey = "agent_scope"

// The order is cumulative. Resolve duplicate credentials to the least privilege.
type agentLevel int

const (
	noAgent agentLevel = iota
	agentRead
	agentProbe
	agentWrite
	agentDangerous
)

var agentCredentials = [...]struct{ scope, env string }{
	agentRead:      {"read", "UAPI_AGENT_READ_TOKEN"},
	agentProbe:     {"probe", "UAPI_AGENT_PROBE_TOKEN"},
	agentWrite:     {"write", "UAPI_AGENT_WRITE_TOKEN"},
	agentDangerous: {"dangerous", "UAPI_AGENT_DANGEROUS_TOKEN"},
}

// Keep internal hyphens. Only an authenticated admin can select a relay channel.
func credential(raw string) string {
	token := strings.TrimSpace(raw)
	if len(token) >= 7 && strings.EqualFold(token[:7], "Bearer ") {
		token = strings.TrimSpace(token[7:])
	}
	return strings.TrimPrefix(token, "sk-")
}

func sameCredential(token, expected string) bool {
	return expected != "" && subtle.ConstantTimeCompare([]byte(token), []byte(expected)) == 1
}

func agentTokenLevel(token string) agentLevel {
	if token != "" {
		for level := agentRead; level <= agentDangerous; level++ {
			if sameCredential(token, credential(os.Getenv(agentCredentials[level].env))) {
				return level
			}
		}
	}
	return noAgent
}

// AgentScope returns the authenticated agent's scope, or "" for ordinary users.
func AgentScope(c *gin.Context) string {
	return c.GetString(agentScopeKey)
}

func requiredAgentLevel(method, route string) agentLevel {
	switch method + " " + route {
	case "GET /api/status", "GET /api/models", "GET /v1/models",
		"GET /api/channel/", "GET /api/channel/:id", "GET /api/channel/search", "GET /api/channel/models",
		"GET /api/virtual-model/", "GET /api/log/", "GET /api/log/stat", "GET /api/option/":
		return agentRead
	case "POST /api/channel/probe/:id", "POST /api/channel/discover/:id",
		"GET /api/channel/update_balance/:id", "POST /api/virtual-model/probe", "POST /v1/chat/completions":
		return agentProbe
	case "POST /api/channel/", "PUT /api/channel/", "PUT /api/virtual-model/":
		// The controllers also check which resources the request would modify.
		return agentWrite
	case "DELETE /api/channel/:id", "PUT /api/option/":
		return agentDangerous
	}
	return noAgent
}

// AgentAuth covers public API routes too, in particular the session exchange.
func AgentAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		checkAgent(c)
	}
}

// Run before session or legacy token authentication. The API group and the
// individual auth guards share the result for this request.
func checkAgent(c *gin.Context) bool {
	if scope, checked := c.Get(agentScopeKey); checked {
		return scope != ""
	}
	headers := c.Request.Header.Values("Authorization")
	if len(headers) == 0 {
		return false
	}
	if len(headers) != 1 {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"success": false, "message": "重复的 Authorization 请求头"})
		return true
	}
	level := agentTokenLevel(credential(headers[0]))
	if level == noAgent {
		c.Set(agentScopeKey, "")
		return false
	}
	required := requiredAgentLevel(c.Request.Method, c.FullPath())
	if required == noAgent || level < required {
		const message = "Agent 令牌无权执行此操作"
		if strings.HasPrefix(c.FullPath(), "/api/") {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"success": false, "message": message})
		} else {
			abortWithMessage(c, http.StatusForbidden, message)
		}
		return true
	}
	c.Set(agentScopeKey, agentCredentials[level].scope)
	// Listing and relay need the default user group, but never a root role.
	c.Set(ctxkey.Id, model.SingleUserId)
	return true
}

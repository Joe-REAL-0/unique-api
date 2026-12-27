//go:build cgo

package controller

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/songquanpeng/one-api/common/config"
	"github.com/songquanpeng/one-api/middleware"
	"github.com/songquanpeng/one-api/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestAgentChannelLifecycle(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil { t.Fatal(err) }
	sql, err := db.DB()
	if err != nil { t.Fatal(err) }
	defer sql.Close()
	sql.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&model.Channel{}, &model.Ability{}); err != nil { t.Fatal(err) }
	previous, cached := model.DB, config.MemoryCacheEnabled
	model.DB, config.MemoryCacheEnabled = db, false
	defer func(){ model.DB, config.MemoryCacheEnabled = previous, cached }()
	for _, scope := range []string{"read", "probe", "write", "dangerous"} {
		t.Setenv("UAPI_AGENT_"+strings.ToUpper(scope)+"_TOKEN", "channel-"+scope)
	}
	r := gin.New()
	group := r.Group("/api/channel", middleware.AgentAuth())
	group.POST("/", AddChannel)
	group.PUT("/", UpdateChannel)
	group.GET("/", GetAllChannels)
	group.GET("/search", SearchChannels)
	group.GET("/:id", GetChannel)
	group.GET("/update_balance/:id", UpdateChannelBalance)
	group.DELETE("/:id", DeleteChannel)
	request := func(scope, method, path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/api/channel/"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer channel-"+scope)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		out := rec.Body.String()
		if strings.Contains(out, "private-") || strings.Contains(out, `"key"`) { t.Fatal("credential field or value disclosed") }
		if rec.Code != want { t.Fatalf("%s %s as %s got %d, want %d: %s", method, path, scope, rec.Code, want, out) }
		return out
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request){
		if req.Header.Get("Authorization") != "Bearer private-key" { t.Error("missing upstream credentials") }
		if req.URL.Path == "/private-base/v1/dashboard/billing/subscription" {
			fmt.Fprint(w, `{"hard_limit_usd":10}`)
		} else { fmt.Fprint(w, `{"total_usage":225}`) }
	}))
	defer upstream.Close()
	create := fmt.Sprintf(`{"name":"demo","type":1,"models":"test","base_url":"%s/private-base","key":"private-key"}`, upstream.URL)
	request("probe", "POST", "", create, 403)
	request("write", "POST", "", strings.Replace(create, "private-key", `private-key\nbatch`, 1), 400)
	request("write", "POST", "", strings.Replace(create, `"name"`, `"status":1,"name"`, 1), 400)
	if !strings.Contains(request("write", "POST", "", create, 200), `"id":1`) {
		t.Fatal("missing channel ID")
	}
	ch, err := model.GetChannelById(1, true)
	if err != nil || ch.Status != model.ChannelStatusManuallyDisabled || ch.Key != "private-key" { t.Fatalf("staging failed: %v", err) }
	if err := db.Model(&model.Channel{}).Where("id = 1").Updates(map[string]any{"other":"private-other", "config":`{"sk":"private-config"}`, "system_prompt":"private-prompt"}).Error; err != nil { t.Fatal(err) }
	for _, path := range []string{"", "search?keyword=demo", "1"} {
		if !strings.Contains(request("read", "GET", path, "", 200), `"name":"demo"`) { t.Fatal("missing channel") }
	}
	for _, body := range []string{
		`{"id":1,"base_url":"https://invalid.example"}`, `{"id":1,"type":2}`, `{"id":1,"config":"{}"}`,
		`{"id":1,"other":"extra"}`, `{"id":1,"key":"new","base_url":""}`, `{"id":1,"models":"x","id":2}`,
		`{"id":1,"BaseURL":"https://invalid.example"}`, `{"id":1,"used_quota":99}`, `{"id":1,"priority":0} {}`,
	} { request("dangerous", "PUT", "", body, 400) }
	request("write", "PUT", "", `{"id":1,"status":1}`, 403)
	request("write", "PUT", "", `{"id":1,"name":"stage","models":"a,b","priority":10}`, 200)
	model.UpdateChannelStatusById(1, model.ChannelStatusEnabled)
	request("write", "PUT", "", `{"id":1,"priority":0}`, 200)
	request("dangerous", "PUT", "", `{"id":1,"status":1}`, 200)
	request("write", "PUT", "", `{"id":1,"name":"live"}`, 403)
	ch, err = model.GetChannelById(1, true)
	if err != nil || ch.GetBaseURL() != upstream.URL+"/private-base" || ch.Name != "stage" || ch.GetPriority() != 0 || ch.Status != 1 { t.Fatalf("unexpected channel state: %v", err) }
	var count int64
	if err := db.Model(&model.Ability{}).Where("channel_id = ? AND enabled = ?", 1, true).Count(&count).Error; err != nil || count != 2 { t.Fatalf("enabled abilities: %d, error: %v", count, err) }
	var balance struct{ Data struct{ Balance float64 `json:"balance"` } `json:"data"` }
	if err := json.Unmarshal([]byte(request("probe", "GET", "update_balance/1", "", 200)), &balance); err != nil || balance.Data.Balance != 7.75 { t.Fatal("incorrect balance") }
	request("write", "DELETE", "1", "", 403)
	request("dangerous", "DELETE", "1", "", 200)
	request("read", "GET", "1", "", 404)
	if err := db.Model(&model.Ability{}).Count(&count).Error; err != nil || count != 0 { t.Fatalf("orphaned abilities: %d, error: %v", count, err) }
}

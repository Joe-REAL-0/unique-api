//go:build cgo

package controller

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/songquanpeng/one-api/common/config"
	"github.com/songquanpeng/one-api/model"
	"github.com/songquanpeng/one-api/relay/channeltype"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestManagementProbes(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&model.Channel{}, &model.Option{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldOptions := model.DB, config.OptionMap
	oldConfig := model.GetVirtualModels()
	model.DB, config.OptionMap = db, map[string]string{}
	defer func() {
		previous, _ := json.Marshal(oldConfig)
		if err := model.UpdateOption(model.VirtualModelsOptionKey, string(previous)); err != nil {
			t.Error(err)
		}
		model.DB, config.OptionMap = oldDB, oldOptions
	}()
	var pings atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" || r.Header.Get("Cookie") != "" {
			t.Error("wrong credentials or forwarded caller headers")
		}
		if r.Method == http.MethodGet {
			fmt.Fprint(w, `{"data":[{"id":"upstream","metadata":"secret"}]}`)
			return
		}
		pings.Add(1)
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"model":"upstream"`) || !strings.Contains(string(body), "ping") {
			t.Error("ping ignored model mapping")
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"secret"}}]}`)
	}))
	defer srv.Close()
	mapping := `{"alias":"upstream"}`
	ch := model.Channel{Id: 10, Type: channeltype.OpenAI, Models: "alias", ModelMapping: &mapping, Key: "secret", BaseURL: &srv.URL, Status: model.ChannelStatusManuallyDisabled}
	if err := db.Create(&ch).Error; err != nil {
		t.Fatal(err)
	}
	ch.Id, ch.Status = 11, model.ChannelStatusEnabled
	if err := db.Create(&ch).Error; err != nil {
		t.Fatal(err)
	}
	if err := model.UpdateOption(model.VirtualModelsOptionKey, `{"routes":[{"name":"route","candidates":[{"channel_id":10,"model":"alias"},{"channel_id":11,"model":"alias"}]}]}`); err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.POST("/discover/:id", DiscoverChannelModels)
	r.POST("/channel/:id", ProbeChannel)
	r.POST("/virtual", ProbeVirtualModel)
	post := func(path, body string, status int, want string) {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Cookie", "admin")
		r.ServeHTTP(w, req)
		if w.Code != status || !strings.Contains(w.Body.String(), want) || strings.Contains(w.Body.String(), "secret") {
			t.Fatalf("%s returned %d %s", path, w.Code, w.Body.String())
		}
	}
	post("/discover/10", "", 200, `"models":["upstream"]`)
	post("/channel/10", `{"model":"ali"}`, 400, "not registered")
	post("/virtual", `{"name":"route","channel_id":11}`, 400, "channel_id")
	post("/virtual", `{"name":"route","channel_id":null,"model":null}`, 400, "channel_id")
	post("/virtual", `{"name":"route","channel_id":11,"model":"wrong"}`, 404, "not found")
	post("/virtual", `{"name":"route","channel_id":10,"model":"alias"}`, 200, "channel disabled")
	if pings.Load() != 0 {
		t.Fatal("unexpected paid probe")
	}
	post("/channel/10", `{}`, 200, `"model":"alias"`)
	if got, err := model.GetChannelById(10, false); err != nil || got.Status != model.ChannelStatusManuallyDisabled || pings.Load() != 1 {
		t.Fatal("direct channel test failed or changed status")
	}
	post("/virtual", `{"name":"route","channel_id":11,"model":"alias"}`, 200, `"active":false`)
	got := model.VirtualRuntimeSnapshot(model.GetVirtualModels().Routes)["route"]
	if len(got) != 2 || got[0].Success || !got[1].Success || got[0].Reason != "channel disabled" || got[1].Active || pings.Load() != 2 {
		t.Fatalf("unexpected probe history: %+v", got)
	}
}

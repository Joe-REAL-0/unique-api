package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func runChannelTest(t *testing.T, exit int, args ...string) string {
	t.Helper()
	var buf bytes.Buffer
	got := Run(append([]string{"channel"}, args...), &buf, &buf)
	if strings.Contains(buf.String(), "private-") { t.Fatal("channel secret appeared in output") }
	if got != exit { t.Fatalf("%s got exit %d, want %d: %s", args[0], got, exit, buf.String()) }
	return buf.String()
}

func TestChannelCLIWorkflow(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("UAPI_CONFIG", filepath.Join(dir, "profiles.json"))
	t.Setenv("UAPI_TOKEN", "private-management")
	t.Setenv("TEST_UPSTREAM_KEY", "private-upstream")
	var status, writes atomic.Int32
	var name atomic.Value
	name.Store("demo")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer private-management" { t.Error("incorrect credential") }
		state := fmt.Sprintf(`{"id":12,"type":1,"name":%q,"models":"m","status":%d,"key":"private-key","base_url":"private-url","config":"private-config","other":"private-legacy","system_prompt":"private-prompt"}`, name.Load(), status.Load())
		switch r.Method+" "+r.URL.Path {
		case "GET /api/channel/", "GET /api/channel/search":
			fmt.Fprintf(w,`{"success":true,"data":[%s]}`,state)
		case "GET /api/channel/12":
			if status.Load() == 0 { http.NotFound(w,r); return }
			fmt.Fprintf(w,`{"success":true,"data":%s}`,state)
		case "POST /api/channel/":
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body)!=nil || body["key"]!="private-upstream" || body["status"]!=float64(2) || body["base_url"]!="https://provider.example/private-path" { t.Error("bad create payload") }
			writes.Add(1); status.Store(2)
			fmt.Fprint(w,`{"success":true,"data":{"id":12,"key":"private-key"}}`)
		case "PUT /api/channel/":
			var patch map[string]any
			if json.NewDecoder(r.Body).Decode(&patch)!=nil || patch["id"]!=float64(12) || len(patch)!=2 { t.Error("expected a minimal patch") }
			if v, ok := patch["name"].(string); ok {
				if r.Header.Get("X-UAPI-Disabled-Only")!="true" { t.Error("unguarded update") }
				name.Store(v)
			} else if v, ok := patch["status"].(float64); ok { status.Store(int32(v)) }
			writes.Add(1)
			fmt.Fprint(w,`{"success":true,"data":{"key":"private-key"}}`)
		case "DELETE /api/channel/12":
			writes.Add(1); status.Store(0)
			fmt.Fprint(w,`{"success":true}`)
		case "POST /api/channel/probe/12":
			var body struct{ Model string `json:"model"` }
			if json.NewDecoder(r.Body).Decode(&body)!=nil { t.Error("bad probe body") }
			fmt.Fprintf(w,`{"success":true,"data":{"channel_id":12,"model":"m","success":%t,"reason":"private-error"}}`, body.Model=="m")
		case "POST /api/channel/discover/12":
			fmt.Fprint(w,`{"success":true,"data":{"models":["m"],"key":"private-key"}}`)
		case "GET /api/channel/update_balance/12":
			fmt.Fprint(w,`{"success":true,"data":{"balance":0,"other":"private-other"}}`)
		default:
			t.Errorf("unexpected %s %s",r.Method,r.URL.Path); http.NotFound(w,r)
		}
	}))
	defer server.Close()
	t.Setenv("UAPI_URL",server.URL)
	file := filepath.Join(dir,"channel.json")
	if err:=os.WriteFile(file,[]byte(`{"type":1,"name":"demo","models":"m","base_url":"https://provider.example/private-path"}`),0600);err!=nil{t.Fatal(err)}
	runChannelTest(t,0,"create","--file",file,"--key-env","TEST_UPSTREAM_KEY","--dry-run")
	if writes.Load()!=0 { t.Fatal("dry-run wrote to server") }
	out:=runChannelTest(t,0,"create","--file",file,"--key-env","TEST_UPSTREAM_KEY","--output","compact")
	if !strings.Contains(out,`"id":12`) { t.Fatal("missing created ID") }
	runChannelTest(t,0,"list")
	runChannelTest(t,0,"list","--keyword","demo")
	runChannelTest(t,0,"get","12","--fields","key,config,base_url,system_prompt")
	if err:=os.WriteFile(file,[]byte(`{"name":"changed"}`),0600);err!=nil{t.Fatal(err)}
	runChannelTest(t,0,"update","12","--file",file)
	for _,cmd:=range []string{"enable","disable","delete"} {
		runChannelTest(t,7,cmd,"12")
		runChannelTest(t,0,cmd,"12","--dry-run")
	}
	if writes.Load()!=2 { t.Fatal("unexpected change") }
	for _,cmd:=range []string{"test","discover","balance"} { runChannelTest(t,7,cmd,"12") }
	runChannelTest(t,0,"test","12","--model","m","--allow-cost")
	runChannelTest(t,1,"test","12","--allow-cost")
	runChannelTest(t,0,"discover","12","--allow-cost")
	runChannelTest(t,0,"balance","12","--allow-cost")
	runChannelTest(t,0,"enable","12","--yes")
	runChannelTest(t,7,"update","12","--file",file)
	runChannelTest(t,0,"disable","12","--yes")
	runChannelTest(t,0,"delete","12","--yes")
	if writes.Load()!=5 { t.Fatalf("unexpected write count %d",writes.Load()) }
}

func TestChannelCLIRejectsAmbiguousInput(t *testing.T) {
	file := filepath.Join(t.TempDir(),"channel.json")
	t.Setenv("TEST_UPSTREAM_KEY","private-value")
	for _, fields := range []string{`"type":1`, `"TYPE":1`, `"key":"private-key"`, `"config":"private-config"`, `"status":1`, `"base_url":"https://x:private-key@provider.example"`, `"priority":null`, `"weight":-1`, `"models":"m"`, `"id":1`, `"group":"g"} {"key":"private-key"`} {
		if err := os.WriteFile(file, []byte(`{"type":1,"name":"demo","models":"m",`+fields+`}`),0600);err!=nil{ t.Fatal(err) }
		runChannelTest(t,2,"create","--file",file,"--key-env","TEST_UPSTREAM_KEY","--dry-run")
	}
	if err := os.WriteFile(file, []byte(`{"type":1,"name":"demo","models":"m","key":"private-value"}`),0600);err!=nil{ t.Fatal(err) }
	f, err := os.Open(file)
	if err!=nil { t.Fatal(err) }
	defer f.Close()
	stdin := os.Stdin
	os.Stdin = f
	defer func(){os.Stdin = stdin}()
	runChannelTest(t,0,"create","--file","-","--dry-run")
}

func TestChannelCLIRejectsUnverifiedMutation(t *testing.T) {
	t.Setenv("UAPI_CONFIG",filepath.Join(t.TempDir(),"profiles.json"))
	t.Setenv("UAPI_TOKEN","private-credential")
	server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		fmt.Fprint(w,`{"success":true,"data":{"id":12,"status":2}}`)
	}))
	defer server.Close()
	t.Setenv("UAPI_URL",server.URL)
	for _, action := range []string{"enable","delete"} {
		out:=runChannelTest(t,1,action,"12","--yes")
		if !strings.Contains(out,"VERIFY_FAILED"){ t.Fatal("unexpected error") }
	}
}

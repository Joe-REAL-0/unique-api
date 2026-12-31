package cli

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProfileCredentialCannotFollowEndpointOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("UAPI_CONFIG", filepath.Join(dir, "profiles.json"))
	t.Setenv("UAPI_TOKEN", "")
	file := filepath.Join(dir, "token")
	if err := os.WriteFile(file, []byte("private-credential"), 0600); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer private-credential" {
			t.Error("wrong credential")
		}
		fmt.Fprint(w, `{"success":false,"message":"failed: private-credential"}`)
	}))
	defer server.Close()
	t.Setenv("UAPI_URL", server.URL)
	if Run([]string{"config", "init", "local", "--url", server.URL, "--token-file", file}, &b, &b) != 0 {
		t.Fatal(b.String())
	}
	if Run([]string{"option", "list"}, &b, &b) != 1 || strings.Contains(b.String(), "private-credential") {
		t.Fatal("business error or redaction failed")
	}
	t.Setenv("UAPI_URL", server.URL+"/other")
	if Run([]string{"option", "list"}, &b, &b) != 3 {
		t.Error("credential unexpectedly reused across endpoints")
	}
}

func TestProbeAndMutationGatesBeforeNetwork(t *testing.T) {
	var b bytes.Buffer
	for _, args := range [][]string{{"option", "set", "RetryTimes", "3"}, {"chat", "example", "hello"}, {"channel", "delete", "1"}} {
		if Run(args, &b, &b) != 7 {
			t.Errorf("%v: %s", args, b.String())
		}
		b.Reset()
	}
}

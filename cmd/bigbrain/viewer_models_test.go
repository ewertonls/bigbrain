package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

// Redirect only the fixed catalog request to an isolated, paused HTTP body.
type fixtureTransport struct {
	target *url.URL
	client http.RoundTripper
}

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "huggingface.co" {
		return nil, os.ErrPermission
	}
	local := r.Clone(r.Context())
	local.URL.Scheme, local.URL.Host, local.Host = f.target.Scheme, f.target.Host, f.target.Host
	return f.client.RoundTrip(local)
}

func TestViewerReturnsModelValidationErrors(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	v := viewer{host: "127.0.0.1:8000", token: "test", workspace: pluginOptions{cwd: root}, db: filepath.Join(root, "db")}
	for _, tc := range []struct{ op, body, code, message string }{
		{"edit", `{"scope":"global","action":"dir","value":"relative"}`, "MODEL_SETTINGS_ERROR", "use an absolute path"},
		{"edit", `{"scope":"global","action":"use","value":"unknown"}`, "MODEL_SETTINGS_ERROR", "cannot select"},
		{"directories", `{"scope":"global","value":"relative"}`, "INVALID_REQUEST", "absolute directory"},
		{"cancel", `{"scope":"global","job":"old"}`, "INVALID_REQUEST", "installation has changed"},
	} {
		req := httptest.NewRequest("POST", "http://"+v.host+"/api/model_"+tc.op, strings.NewReader(tc.body))
		req.Header.Set("Origin", "http://"+v.host)
		req.Header.Set("Authorization", "Bearer test")
		w := httptest.NewRecorder()
		v.ServeHTTP(w, req)
		var reply protocol.Response
		if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
			t.Fatal(err)
		}
		if w.Code != http.StatusBadRequest || reply.Error == nil || reply.Error.Code != tc.code || !strings.Contains(reply.Error.Message, tc.message) {
			t.Errorf("%s: %d %s", tc.op, w.Code, w.Body.String())
		}
	}
}

func TestViewerInstallOutlivesRequestAndCancelsPartialTransfer(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	dir := filepath.Join(root, "models")
	if _, err := writeModelSettings("dir", "global", dir); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch filepath.Base(r.URL.Path) {
		case "config.json":
			// The installer checks the pinned bytes before requesting the tokenizer.
			const config = "{\r\n    \"max_length\": null,\r\n    \"normalize\": true,\r\n    \"embedding_dtype\": \"int8\"\r\n}"
			_, _ = io.WriteString(w, config)
			return
		case "tokenizer.json":
			w.Header().Set("Content-Length", "7417320")
			_, _ = w.Write(make([]byte, 1<<20))
		default:
			http.NotFound(w, r)
			return
		}
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	previous := http.DefaultTransport
	http.DefaultTransport = fixtureTransport{target, previous}
	defer func() { http.DefaultTransport = previous }()
	v := viewer{host: "127.0.0.1:8000", token: "test", workspace: pluginOptions{cwd: root}, db: filepath.Join(root, "db")}
	defer v.install.stop()
	call := func(op, body string) installJob {
		t.Helper()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		req := httptest.NewRequestWithContext(ctx, "POST", "http://"+v.host+"/api/model_"+op, strings.NewReader(body))
		req.Header.Set("Origin", "http://"+v.host)
		req.Header.Set("Authorization", "Bearer test")
		w := httptest.NewRecorder()
		v.ServeHTTP(w, req)
		var reply struct{ Result installJob }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &reply) != nil {
			t.Fatalf("%s: %s", op, w.Body.String())
		}
		return reply.Result
	}
	job := call("install", `{"scope":"global","value":"blink-multilingual"}`)
	if job.ID == "" || job.State != "running" || job.Directory != dir {
		t.Fatalf("initial job: %+v", job)
	}
	await := func(ready func(installJob) bool) installJob {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for {
			current := call("job", `{"scope":"global"}`)
			if current.ID != job.ID {
				t.Fatalf("job changed: %+v", current)
			}
			if ready(current) {
				return current
			}
			if time.Now().After(deadline) {
				t.Fatalf("timed out: %+v", current)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	progress := await(func(j installJob) bool { return j.Received > 84 })
	if progress.Phase != "downloading" || progress.File != "tokenizer.json" || progress.Received != (1<<20)+84 || progress.Total != 71417492 {
		t.Fatalf("incorrect byte progress: %+v", progress)
	}
	call("cancel", `{"scope":"global","job":"`+job.ID+`"}`)
	await(func(j installJob) bool { return j.State == "canceled" })
	files, err := os.ReadDir(filepath.Join(dir, "blink-multilingual"))
	if err != nil || len(files) != 1 || files[0].Name() != ".install.lock" || !files[0].Type().IsRegular() {
		t.Fatalf("expected only the persistent install lock after cancellation: %v %v", files, err)
	}
	if _, err := os.Stat(v.db); !os.IsNotExist(err) {
		t.Fatalf("viewer started a daemon: %v", err)
	}
}

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestExplorerLearningHTTPRejectsInvalidInputsBeforeOpeningDatabase(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	if _, err := initProject("A"); err != nil {
		t.Fatal(err)
	}
	v := viewer{host: "127.0.0.1:12345", token: "test", workspace: pluginOptions{cwd: root}, db: filepath.Join(root, "db")}
	for _, tc := range []struct{ name, body, code string }{
		{"experiences", `{"scope":"project:B"}`, "INVALID_SCOPE"},
		{"experience", `{"scope":"project:B","id":"private"}`, "INVALID_SCOPE"},
		{"evidence", `{"scope":"project:B","id":"private"}`, "INVALID_SCOPE"},
		{"application", `{"scope":"project:B","event_id":"x","application_id":""}`, "INVALID_SCOPE"},
		{"revision", `{"scope":"project:A","knowledge_id":"family","include_global":false,"revision":null}`, "INVALID_REQUEST"},
		{"revision", `{"scope":"project:A","knowledge_id":"public","include_global":true,"revision":1}`, "INVALID_SCOPE"},
		{"revision", `{"scope":"project:A","knowledge_id":"family","include_global":false,"revision":1,"knowledge_scope":"project:B"}`, "INVALID_SCOPE"},
		{"revision", `{"scope":"project:A","knowledge_id":"family","include_global":false,"revision":1,"knowledge_scope":"global"}`, "INVALID_SCOPE"},
		{"briefing", `{"scope":"project:A","experience_id":"x","include_global":false,"goal":"a different task","max_items":1,"max_content_bytes":200}`, "INVALID_REQUEST"},
		{"briefing", `{"scope":"project:A","scope":"project:B","experience_id":"x","include_global":false,"max_items":1,"max_content_bytes":200}`, "INVALID_REQUEST"},
		{"briefing", `{"scope":"project:B","experience_id":"x","include_global":false,"max_items":1,"max_content_bytes":200}`, "INVALID_SCOPE"},
	} {
		r := httptest.NewRequest(http.MethodPost, "http://"+v.host+"/api/"+tc.name, strings.NewReader(tc.body))
		r.Header.Set("Authorization", "Bearer "+v.token)
		r.Header.Set("Origin", "http://"+v.host)
		w := httptest.NewRecorder()
		v.ServeHTTP(w, r)
		var response protocol.Response
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if w.Code != http.StatusBadRequest || response.Error == nil || response.Error.Code != tc.code {
			t.Errorf("%s: %d %s", tc.name, w.Code, w.Body.String())
		}
	}
	if _, err := os.Stat(v.db); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid request opened a database: %v", err)
	}
}

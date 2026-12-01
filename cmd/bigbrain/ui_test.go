package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestViewerRequestBoundary(t *testing.T) {
	root := t.TempDir()
	v := viewer{host: "127.0.0.1:12345", token: "secret", workspace: pluginOptions{cwd: root}, db: root + "/db"}
	for _, tc := range []struct {
		method, path, host, token, origin string
		want                              int
	}{
		{"GET", "/", "127.0.0.1:12345", "", "", 200},
		{"GET", "/api/status", "127.0.0.1:12345", "", "", 403},
		{"GET", "/api/status", "127.0.0.1:12345", "bad", "", 403},
		{"GET", "/api/status", "wrong", "secret", "", 403},
		{"GET", "/api/status", "127.0.0.1:12345", "secret", "http://other", 403},
		{"GET", "/api/status", "127.0.0.1:12345", "secret", "", 200},
		{"POST", "/api/query", "127.0.0.1:12345", "secret", "", 403},
	} {
		r := httptest.NewRequest(tc.method, "http://"+tc.host+tc.path, nil)
		if tc.token != "" {
			r.Header.Set("Authorization", "Bearer "+tc.token)
		}
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		w := httptest.NewRecorder()
		v.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatalf("%s %s %s: %d", tc.method, tc.host, tc.path, w.Code)
		}
	}
}

func TestLearningReviewRequiresExplicitLaunchAndOriginalProject(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("CODEX_THREAD_ID", "environment-session")
	if _, err := uiCommand(&options{}, []string{"--cwd", root, "--review"}); err == nil {
		t.Fatal("environment session enabled browser review without explicitly selecting a session")
	}
	for _, optIn := range []bool{false, true} {
		workspace := t.TempDir()
		v := viewer{workspace: pluginOptions{cwd: workspace, session: "test"}, db: workspace + "/db"}
		launch, err := v.currentBinding(t.Context(), true)
		if err != nil || !launch.ModelsOnly {
			t.Fatalf("models-only launch: %v %v", launch, err)
		}
		v.learningReview = optIn && sessionReviewBinding(launch)
		if err := os.WriteFile(filepath.Join(workspace, localProjectFile), []byte("new\n"), 0600); err != nil {
			t.Fatal(err)
		}
		status, err := v.bootstrap(t.Context())
		if err != nil || status.Binding.Scope != "project:new" || status.LearningReviewWritable {
			t.Fatalf("unbound launch gained writing after init: %+v %v", status, err)
		}
	}
}

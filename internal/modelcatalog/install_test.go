package modelcatalog

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// A two-row WordPiece bundle exercises the real loader without release files.
func fixture() (entry, map[string][]byte) {
	header := `{"embeddings":{"dtype":"I8","shape":[2,256],"data_offsets":[0,512]}}`
	header += strings.Repeat(" ", (8-len(header)%8)%8)
	weights := binary.LittleEndian.AppendUint64(nil, uint64(len(header)))
	weights = append(weights, header...)
	data := map[string][]byte{
		"config.json": []byte(`{"normalize":true,"embedding_dtype":"int8","max_length":null}`),
		"tokenizer.json": []byte(`{"version":"1.0","model":{"type":"WordPiece","vocab":{"[UNK]":0,"word":1},
			"unk_token":"[UNK]","continuing_subword_prefix":"##","max_input_chars_per_word":100},
			"normalizer":{"type":"BertNormalizer","clean_text":true,"handle_chinese_chars":true,"lowercase":true},
			"pre_tokenizer":{"type":"Sequence","pretokenizers":[{"type":"BertPreTokenizer"},{"type":"FixedLength","length":32}]}}`),
		"model.safetensors": append(weights, make([]byte, 512)...),
	}
	e := entry{Model: Model{ID: "tiny", Repo: "fixture/tiny", Revision: strings.Repeat("a", 40)}}
	for i, name := range filenames {
		e.files[i] = pin{int64(len(data[name])), fmt.Sprintf("%x", sha256.Sum256(data[name]))}
	}
	return e, data
}

// Route only requests for the expected pinned source to the local HTTP server.
type fixtureTransport struct {
	target *url.URL
	entry  entry
}

func (ft fixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	prefix := "/" + ft.entry.Repo + "/resolve/" + ft.entry.Revision + "/"
	name, ok := strings.CutPrefix(req.URL.Path, prefix)
	if req.Method != http.MethodGet || req.URL.Host != "huggingface.co" || req.URL.Scheme != "https" ||
		!ok || !slices.Contains(filenames[:], name) || req.URL.RawQuery != "" {
		return nil, fmt.Errorf("unexpected model request %s %s", req.Method, req.URL)
	}
	local := req.Clone(req.Context())
	local.URL.Scheme, local.URL.Host = ft.target.Scheme, ft.target.Host
	return http.DefaultTransport.RoundTrip(local)
}

func fixtureStore(t *testing.T, dir, target string, e entry) *Store {
	t.Helper()
	u, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	s := New(dir)
	s.entries = []entry{e}
	s.client.Transport = fixtureTransport{u, e}
	return s
}

// The second installer runs in a fresh process with a separate client and lock
// descriptor. Signal the parent only after observing contention on disk.
func TestInstallerProcess(t *testing.T) {
	target := os.Getenv("BB_TEST_INSTALL_SERVER")
	if target == "" {
		t.Skip("subprocess for TestConcurrentInstall")
	}
	e, _ := fixture()
	s := fixtureStore(t, os.Getenv("BB_TEST_INSTALL_DIR"), target, e)
	_, err := s.Install(t.Context(), e.ID, func(p Progress) {
		if p.Phase == "waiting" {
			fmt.Println("waiting for lock")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentInstall(t *testing.T) {
	for _, cancelFirst := range []bool{false, true} {
		t.Run(fmt.Sprintf("cancel_first_%t", cancelFirst), func(t *testing.T) {
			e, data := fixture()
			var requests atomic.Int32
			paused := make(chan struct{})
			hold, release := context.WithCancel(t.Context())
			defer release()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body := data[filepath.Base(r.URL.Path)]
				w.Header().Set("Content-Length", strconv.Itoa(len(body)))
				if requests.Add(1) == 1 {
					half := len(body) / 2
					w.Write(body[:half])
					w.(http.Flusher).Flush()
					close(paused)
					select {
					case <-hold.Done():
					case <-r.Context().Done():
						return
					}
					body = body[half:]
				}
				w.Write(body)
			}))
			t.Cleanup(server.Close)
			store := fixtureStore(t, t.TempDir(), server.URL, e)
			ctx, stop := context.WithTimeout(t.Context(), 30*time.Second)
			defer stop()
			first, cancel := context.WithCancel(ctx)
			defer cancel()
			var progress []Progress
			done := make(chan error, 1)
			go func() {
				_, err := store.Install(first, e.ID, func(p Progress) { progress = append(progress, p) })
				done <- err
			}()
			select {
			case <-paused:
			case <-ctx.Done():
				t.Fatal("first response did not reach the mid-body barrier")
			}
			child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestInstallerProcess$")
			child.Env = append(os.Environ(), "BB_TEST_INSTALL_SERVER="+server.URL, "BB_TEST_INSTALL_DIR="+store.dir)
			child.Stderr = os.Stderr
			stdout, err := child.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := child.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if child.ProcessState == nil {
					stop()
					child.Wait()
				}
			}()
			output := bufio.NewScanner(stdout)
			if !output.Scan() || output.Text() != "waiting for lock" {
				t.Fatalf("second installer did not reach the lock: %s", output.Text())
			}
			lock, err := os.OpenFile(filepath.Join(store.dir, e.ID, ".install.lock"), os.O_RDWR, 0)
			if err != nil {
				t.Fatal(err)
			}
			err = unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB)
			lock.Close()
			if !errors.Is(err, unix.EWOULDBLOCK) {
				t.Fatalf("model lock file should be held during download: %v", err)
			}
			models, err := store.List()
			if err != nil || len(models) != 0 || requests.Load() != 1 {
				t.Fatalf("partial installation visible or duplicate transfer: %v, %v, requests=%d", models, err, requests.Load())
			}
			if _, err := os.Lstat(filepath.Join(store.dir, e.ID, e.Revision)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("final revision path exists before publication: %v", err)
			}
			if cancelFirst {
				cancel()
			} else {
				release()
			}
			if err := <-done; (cancelFirst && !errors.Is(err, context.Canceled)) || (!cancelFirst && err != nil) {
				t.Fatalf("first installer: %v", err)
			}
			var received int64
			total := e.describe().Bytes
			for _, p := range progress {
				if p.Total != total || p.Received < received || p.Received > p.Total {
					t.Fatalf("invalid download progress: %+v", p)
				}
				received = p.Received
			}
			if !cancelFirst && received != total {
				t.Fatalf("reported %d bytes for complete transfer", received)
			}
			for output.Scan() {
				t.Log(output.Text())
			}
			if err := child.Wait(); err != nil {
				t.Fatal(err)
			}
			models, err = store.List()
			if err != nil || len(models) != 1 || !models[0].Installed {
				t.Fatalf("installed models: %v, %v", models, err)
			}
			assertTree(t, store.dir, e, data)
			want := int32(3)
			if cancelFirst {
				want++ // the canceled first GET
			}
			if got := requests.Load(); got != want {
				t.Fatalf("got %d requests, want %d", got, want)
			}
			if _, err := store.Install(ctx, e.Repo, nil); err != nil || requests.Load() != want {
				t.Fatalf("repeat install: %v, extra requests=%d", err, requests.Load()-want)
			}
			assertTree(t, store.dir, e, data)
		})
	}
}

func assertTree(t *testing.T, root string, e entry, data map[string][]byte) {
	t.Helper()
	want := map[string][]byte{".": nil, e.ID: nil, filepath.Join(e.ID, e.Revision): nil}
	want[filepath.Join(e.ID, ".install.lock")] = []byte{}
	for name, body := range data {
		want[filepath.Join(e.ID, e.Revision, name)] = body
	}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		body, ok := want[rel]
		if !ok || d.IsDir() != (body == nil) {
			return fmt.Errorf("unexpected entry %s", rel)
		}
		delete(want, rel)
		if !d.IsDir() {
			got, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(got, body) {
				return fmt.Errorf("wrong contents for %s: %v", rel, err)
			}
		}
		return nil
	})
	if err != nil || len(want) != 0 {
		t.Fatalf("published tree: %v, %d entries missing", err, len(want))
	}
}

func TestFailedInstallPreservesPreviousRevision(t *testing.T) {
	e, data := fixture()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(data[filepath.Base(r.URL.Path)])
	}))
	t.Cleanup(server.Close)
	root := t.TempDir()
	original := fixtureStore(t, root, server.URL, e)
	if _, err := original.Install(t.Context(), e.ID, nil); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ fault, diagnostic string }{
		{"wrong hash", "SHA-256 mismatch"}, {"short body", "bytes"}, {"long body", "exceeds"},
		{"missing file", "HTTP 404"}, {"incompatible bundle", "native Blink loader"},
	} {
		t.Run(tc.fault, func(t *testing.T) {
			next := e
			next.Revision = strings.Repeat("b", 40)
			badConfig := []byte(`{"normalize":false,"embedding_dtype":"int8"}`)
			if tc.fault == "incompatible bundle" {
				next.files[0] = pin{int64(len(badConfig)), fmt.Sprintf("%x", sha256.Sum256(badConfig))}
			}
			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				name := filepath.Base(r.URL.Path)
				payload := bytes.Clone(data[name])
				if name == "config.json" {
					switch tc.fault {
					case "wrong hash":
						payload[0] ^= 1
					case "short body":
						payload = payload[:len(payload)-1]
					case "long body":
						w.(http.Flusher).Flush() // unknown Content-Length
						payload = append(payload, ' ')
					case "missing file":
						http.NotFound(w, r)
						return
					case "incompatible bundle":
						payload = badConfig
					}
				}
				w.Write(payload)
			}))
			defer srv.Close()
			nextStore := fixtureStore(t, root, srv.URL, next)
			_, err := nextStore.Install(t.Context(), next.ID, nil)
			if err == nil || !strings.Contains(err.Error(), tc.diagnostic) || !strings.Contains(err.Error(), "config.json") {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.fault != "incompatible bundle" && requests.Load() != 1 {
				t.Fatalf("download continued after invalid config.json: %d requests", requests.Load())
			}
			assertTree(t, root, e, data)
			models, err := original.List()
			if err != nil || len(models) != 1 || !models[0].Installed {
				t.Fatalf("previous revision unavailable: %v, %v", models, err)
			}
		})
	}
}

func TestDamagedLocalBundle(t *testing.T) {
	for _, fault := range []string{"corrupt", "missing", "extra", "symlink"} {
		t.Run(fault, func(t *testing.T) {
			e, data := fixture()
			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				w.Write(data[filepath.Base(r.URL.Path)])
			}))
			defer srv.Close()
			store := fixtureStore(t, t.TempDir(), srv.URL, e)
			m, err := store.Install(t.Context(), e.ID, nil)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(m.Path, "model.safetensors")
			switch fault {
			case "corrupt":
				data["model.safetensors"][0] ^= 1
				err = os.WriteFile(path, data["model.safetensors"], 0600)
			case "missing":
				err = os.Remove(path)
			case "extra":
				err = os.Mkdir(filepath.Join(m.Path, "nested-stage"), 0700)
			case "symlink":
				other := filepath.Join(t.TempDir(), "weights")
				if err = os.Rename(path, other); err == nil {
					err = os.Symlink(other, path)
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			found, err := store.Search(e.Repo)
			if err != nil || len(found) != 1 || found[0].Installed || found[0].Problem == "" {
				t.Fatalf("damaged model status: %v, %v", found, err)
			}
			if models, err := store.List(); err != nil || len(models) != 0 {
				t.Fatalf("damaged model listed: %v, %v", models, err)
			}
			if _, err := store.Install(t.Context(), e.ID, nil); err == nil || !strings.Contains(err.Error(), "Move it aside") || requests.Load() != 3 {
				t.Fatalf("damaged bundle overwritten or fetched: %v, requests=%d", err, requests.Load())
			}
		})
	}
}

func TestInstalledBundlePermissions(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read files with mode 000")
	}
	e, data := fixture()
	store := New(t.TempDir())
	store.entries = []entry{e}
	dir := filepath.Join(store.dir, e.ID, e.Revision)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for name, body := range data {
		if err := os.WriteFile(filepath.Join(dir, name), body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	config := filepath.Join(dir, "config.json")
	if err := os.Chmod(config, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := store.List(); !errors.Is(err, os.ErrPermission) {
		t.Errorf("list: want permission error, got %v", err)
	}
	if _, err := store.Search(e.ID); !errors.Is(err, os.ErrPermission) {
		t.Errorf("search: want permission error, got %v", err)
	}
	if _, err := store.Install(t.Context(), e.ID, nil); !errors.Is(err, os.ErrPermission) {
		t.Errorf("install: want permission error, got %v", err)
	}
	bundle, err := store.Resolve(e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bundle.Inspect(); !errors.Is(err, os.ErrPermission) {
		t.Errorf("inspect: want permission error, got %v", err)
	}
	if err := os.Chmod(config, 0600); err != nil {
		t.Fatal(err)
	}
	if models, err := store.List(); err != nil || len(models) != 1 || !models[0].Installed {
		t.Fatalf("list after restoring read access: %v, %v", models, err)
	}
	// A previously published revision can be verified without creating a lock.
	parent := filepath.Dir(dir)
	if err := os.Chmod(parent, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(parent, 0700) })
	if m, err := store.Install(t.Context(), e.ID, nil); err != nil || !m.Installed {
		t.Fatalf("repeat install in read-only store: %v, %v", m, err)
	}
}

func TestDownloadRedirects(t *testing.T) {
	for _, tc := range []struct {
		url string
		ok  bool
	}{
		{"https://huggingface.co/api/resolve-cache", true}, {"https://us.aws.cdn.hf.co/signed", true},
		{"https://cas-bridge.xethub.hf.co/file", true}, {"http://us.aws.cdn.hf.co/file", false},
		{"https://huggingface.co.example.org/file", false}, {"https://evilcdn.hf.co/file", false},
		{"https://huggingface.co@evil.example/file", false}, {"https://user@huggingface.co/file", false},
		{"https://us.aws.cdn.hf.co:8443/file", false},
	} {
		req, err := http.NewRequest(http.MethodGet, tc.url, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := checkRedirect(req, nil) == nil; got != tc.ok {
			t.Errorf("redirect %s accepted=%t, want %t", tc.url, got, tc.ok)
		}
		if err := checkRedirect(req, make([]*http.Request, 10)); err == nil {
			t.Errorf("redirect loop accepted for %s", tc.url)
		}
	}
}

func TestStorePaths(t *testing.T) {
	e, _ := fixture()
	root := t.TempDir()
	for _, field := range []string{"id", "repo", "revision"} {
		bad := e
		switch field {
		case "id":
			bad.ID = "../elsewhere"
		case "repo":
			bad.Repo = "owner/../../elsewhere"
		case "revision":
			bad.Revision = "../elsewhere"
		}
		if _, err := bad.location(root); err == nil {
			t.Errorf("unsafe catalog %s accepted", field)
		}
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, e.ID)); err != nil {
		t.Fatal(err)
	}
	s := New(root)
	s.entries = []entry{e}
	if _, err := s.Install(t.Context(), e.ID, nil); err == nil {
		t.Fatal("accepted model directory symlink")
	}
	if children, err := os.ReadDir(outside); err != nil || len(children) != 0 {
		t.Fatalf("escaped store: %v, %v", children, err)
	}
}

func TestInstallRejectsWritableStoreAncestors(t *testing.T) {
	e, _ := fixture()
	for _, throughSymlink := range []bool{false, true} {
		t.Run(fmt.Sprintf("symlink_%t", throughSymlink), func(t *testing.T) {
			base := t.TempDir()
			shared := filepath.Join(base, "shared")
			if err := os.Mkdir(shared, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(shared, 0777); err != nil {
				t.Fatal(err)
			}
			root := filepath.Join(shared, "models")
			if throughSymlink {
				link := filepath.Join(base, "link")
				if err := os.Symlink(shared, link); err != nil {
					t.Fatal(err)
				}
				root = filepath.Join(link, "models")
			}
			store := New(root)
			store.entries = []entry{e}
			if _, err := store.Search(e.ID); err == nil || !strings.Contains(err.Error(), "protected from other users") {
				t.Fatalf("catalog trusted writable store ancestor: %v", err)
			}
			if _, err := store.List(); err == nil || !strings.Contains(err.Error(), "protected from other users") {
				t.Fatalf("list trusted writable store ancestor: %v", err)
			}
			if _, err := store.Install(t.Context(), e.ID, nil); err == nil || !strings.Contains(err.Error(), "protected from other users") {
				t.Fatalf("accepted writable store ancestor: %v", err)
			}
			bundle, err := store.Resolve(e.ID, e.Revision)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := bundle.Inspect(); err == nil || !strings.Contains(err.Error(), "protected from other users") {
				t.Fatalf("inspect trusted writable store ancestor: %v", err)
			}
			if _, err := os.Lstat(filepath.Join(shared, "models")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("created files below writable ancestor: %v", err)
			}
		})
	}
}

func TestInstallRejectsWritableLockFile(t *testing.T) {
	e, _ := fixture()
	root := t.TempDir()
	parent := filepath.Join(root, e.ID)
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(parent, ".install.lock")
	if err := os.WriteFile(lock, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(lock, 0666); err != nil {
		t.Fatal(err)
	}
	store := New(root)
	store.entries = []entry{e}
	if _, err := store.Install(t.Context(), e.ID, nil); err == nil || !strings.Contains(err.Error(), "private regular file") {
		t.Fatalf("accepted writable lock file: %v", err)
	}
}

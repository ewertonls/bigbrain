package daemon

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ewertonls/bigbrain/internal/protocol"
	"github.com/ewertonls/bigbrain/internal/store"
)

func TestConnectOnlyDoesNotStartDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new-db")
	ctx := ConnectOnly(t.Context())
	client, err := Connect(ctx, path, true)
	var unavailable *protocol.Error
	if client != nil || !errors.As(err, &unavailable) || unavailable.Code != "DAEMON_UNAVAILABLE" {
		t.Fatalf("expected a stopped daemon error, got client %v, err %v", client, err)
	}
	if client, err = Connect(ctx, path, false); client != nil || err != nil {
		t.Fatalf("status probe returned client %v, err %v", client, err)
	}
	if _, err = os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("connect-only created the database directory: %v", err)
	}
}

func TestOperationReleasesDatabaseLockAfterPanic(t *testing.T) {
	state := &serverState{identity: protocol.StatusResult{InstanceID: "test"}}
	handler := operation(state, func(protocol.RecordRequest) (protocol.WriteResult, error) {
		panic("store panic")
	})
	body := strings.NewReader(`{"scope":"project:test","key":"one","text":"Memory","source":"Fixture"}`)
	request := httptest.NewRequest(http.MethodPost, "/v1/record", body)
	request.Header.Set(instanceHeader, state.identity.InstanceID)
	request.Header.Set(versionHeader, strconv.Itoa(protocol.Version))

	func() {
		defer func() {
			if recovered := recover(); recovered != "store panic" {
				t.Fatalf("expected store panic, got %v", recovered)
			}
		}()
		handler(httptest.NewRecorder(), request)
	}()

	if !state.databaseMu.TryLock() {
		t.Fatal("database lock is still held after operation panicked")
	}
	state.databaseMu.Unlock()
}

type disconnectedProducer struct {
	*httptest.ResponseRecorder
	reached, disconnect chan struct{}
}

func (p *disconnectedProducer) Write([]byte) (int, error) {
	close(p.reached)
	<-p.disconnect
	return 0, errors.New("producer disconnected")
}

func TestPrepareReleasesStoreBeforeProducerReceivesBundle(t *testing.T) {
	state := &serverState{identity: protocol.StatusResult{InstanceID: "producer-test"}}
	prepare := operation(state, func(r protocol.LearningPrepareRequest) (protocol.LearningPrepareResult, error) {
		return protocol.BuildLearningBundle(r, nil, false)
	})
	read := operation(state, func(r protocol.ExperienceReadRequest) (string, error) { return r.ID, nil })
	handler := state.routesWithLearning(learningRoute{"learning-prepare-v1", prepare}, learningRoute{"experience-read-v1", read})
	request := func(op, body string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/v1/"+op, strings.NewReader(body))
		r.Header.Set(instanceHeader, state.identity.InstanceID)
		r.Header.Set(versionHeader, strconv.Itoa(protocol.Version))
		return r
	}
	producer := &disconnectedProducer{httptest.NewRecorder(), make(chan struct{}), make(chan struct{})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		handler.ServeHTTP(producer, request("learning-prepare-v1", `{"scope":"project:A","experience_id":"episode","base":null}`))
	}()
	defer func() { close(producer.disconnect); <-done }()
	select {
	case <-producer.reached:
	case <-time.After(3 * time.Second):
		t.Fatal("producer did not receive a response")
	}
	second := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, request("experience-read-v1", `{"scope":"project:A","id":"episode"}`))
		second <- w
	}()
	select {
	case w := <-second:
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"result":"episode"`) {
			t.Fatalf("independent episode read failed: %s", w.Body.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("blocked producer prevented an independent episode read")
	}
}

func TestModelStatusIsIndependentOfGraphOperations(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "off")
	state := &serverState{database: &store.Store{}, identity: protocol.StatusResult{InstanceID: "test"}}
	request := httptest.NewRequest(http.MethodPost, "/v1/model-status", strings.NewReader(`{"scope":"global"}`))
	request.Header.Set(instanceHeader, state.identity.InstanceID)
	request.Header.Set(versionHeader, strconv.Itoa(protocol.Version))
	response := httptest.NewRecorder()
	done := make(chan struct{})
	state.databaseMu.Lock()
	defer func() {
		state.databaseMu.Unlock()
		<-done
	}()
	go func() {
		defer close(done)
		state.routes().ServeHTTP(response, request)
	}()
	select {
	case <-done:
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"state":"disabled"`) {
			t.Fatalf("unexpected model status: %d %s", response.Code, response.Body.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("model status waited for the graph lock")
	}
}

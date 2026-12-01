package daemon

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

// The frozen replies represent two builds speaking v1. Exercise the existing
// client decoder and operation handler without advertising a real capability.
func TestLearningContractWireSpike(t *testing.T) {
	const legacy = `{"version":1,"result":{"running":true,"database_id":"db","instance_id":"i","pid":1,"state":"running"}}`
	const extended = `{"version":1,"result":{"running":true,"database_id":"db","instance_id":"i","pid":1,"state":"running","capabilities":{"read":["task-advice-v1"],"write":["experience-start-v1"]}}}`
	for _, tc := range []struct {
		name, response string
		wantCapability bool
	}{
		{"legacy status", legacy, false},
		{"extended status", extended, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &Client{http: &http.Client{Transport: frozenStatusReply(tc.response)}}
			var status protocol.StatusResult
			if err := client.request(t.Context(), http.MethodGet, "/status", nil, &status); err != nil {
				t.Fatal(err)
			}
			if !status.Running || status.DatabaseID != "db" || status.InstanceID != "i" || status.PID != 1 || status.State != "running" {
				t.Fatalf("v1 identity fields: %+v", status)
			}
			var advertised struct {
				Capabilities *struct {
					Read  []string `json:"read"`
					Write []string `json:"write"`
				} `json:"capabilities"`
			}
			if err := client.request(t.Context(), http.MethodGet, "/status", nil, &advertised); err != nil {
				t.Fatal(err)
			}
			if !tc.wantCapability {
				if advertised.Capabilities != nil {
					t.Fatal("legacy status advertised capabilities")
				}
				return
			}
			caps := advertised.Capabilities
			if caps == nil || len(caps.Read) != 1 || caps.Read[0] != "task-advice-v1" || len(caps.Write) != 1 || caps.Write[0] != "experience-start-v1" {
				t.Fatalf("capabilities: %+v", caps)
			}
		})
	}

	t.Run("extended record rejected before write", func(t *testing.T) {
		state := &serverState{identity: protocol.StatusResult{InstanceID: "i"}}
		handle := operation(state, func(protocol.RecordRequest) (protocol.WriteResult, error) {
			t.Fatal("extended request reached the legacy writer")
			return protocol.WriteResult{}, nil
		})
		const body = `{"scope":"project:test","key":"saved","text":"observation","source":"fixture","execution_id":"run"}`
		r := httptest.NewRequest(http.MethodPost, "/v1/record", strings.NewReader(body))
		r.Header.Set(versionHeader, "1")
		r.Header.Set(instanceHeader, "i")
		w := httptest.NewRecorder()
		handle(w, r)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"code":"INVALID_REQUEST"`) {
			t.Fatalf("unexpected legacy response: %d %s", w.Code, w.Body.String())
		}
	})
}

type frozenStatusReply string

func (reply frozenStatusReply) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(reply)))}, nil
}

package daemon

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

func TestLearningResponseEnvelopeLimit(t *testing.T) {
	var empty bytes.Buffer
	if err := protocol.Encode(&empty, "", nil); err != nil {
		t.Fatal(err)
	}
	for _, extra := range []int{0, 1} {
		state := &serverState{identity: protocol.StatusResult{InstanceID: "instance"}}
		handle := operation(state, func(protocol.ModelStatusRequest) (string, error) {
			return strings.Repeat("a", protocol.MaxLearningResponseBytes-empty.Len()+extra), nil
		})
		r := httptest.NewRequest(http.MethodPost, "/v1/experience-read-v1", strings.NewReader(`{"scope":"global"}`))
		r.Header.Set(versionHeader, "1")
		r.Header.Set(instanceHeader, "instance")
		w := httptest.NewRecorder()
		handle(w, r)
		if extra == 0 {
			if w.Code != 200 || w.Body.Len() != protocol.MaxLearningResponseBytes {
				t.Fatalf("exact envelope: status %d, %d bytes", w.Code, w.Body.Len())
			}
		} else if w.Code == 200 || !strings.Contains(w.Body.String(), `"code":"INVALID_RESPONSE"`) {
			t.Fatalf("oversize envelope: status %d, %d bytes", w.Code, w.Body.Len())
		}
	}
}

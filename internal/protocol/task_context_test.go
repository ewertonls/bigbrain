package protocol

import (
	"strings"
	"testing"
)

func TestTaskContextWireTypes(t *testing.T) {
	keys := []string{"language", "target.os", "target.arch", "build.linkage", "deployment.mode", "library.name", "library.version", "runtime.version"}
	facts := TaskContext{"native_library.available": false}
	for _, key := range keys {
		facts[key] = strings.Repeat("é", 128)
	}
	if err := facts.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []TaskContext{
		nil, {"language": false}, {"native_library.available": "false"}, {"custom": true},
		{"target.os": strings.Repeat("é", 129)}, {"target.os": "mac\x00os"}, {"language": string([]byte{0xff})},
	} {
		if err := invalid.Validate(); err == nil {
			t.Fatalf("invalid context accepted: %q", invalid)
		}
	}
}

package protocol

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLearningWireStrictness(t *testing.T) {
	type origin struct {
		Source string `json:"source"`
	}
	type request struct {
		Revision *int64            `json:"revision"`
		Observed bool              `json:"observed"`
		Origins  map[string]origin `json:"origins"`
	}
	const valid = `{"revision":null,"observed":false,"origins":{"lang":{"source":"check"}}}`
	for _, input := range []string{valid, strings.Replace(valid, "check", `\ud83d\ude00`, 1), strings.Replace(valid, "check", `\\ud800`, 1), valid + strings.Repeat(" ", MaxLearningBytes-len(valid))} {
		var dst request
		if err := DecodeLearningRequest(strings.NewReader(input), &dst); err != nil {
			t.Fatal(err)
		}
	}
	for _, input := range []string{
		valid + strings.Repeat(" ", MaxLearningBytes-len(valid)+1),
		strings.Replace(valid, "check", strings.Repeat("&", 11000), 1),
		valid + "{}", "{}", "[]", "null", valid[:len(valid)-1],
		strings.Replace(valid, `"observed":false`, `"observed":null`, 1),
		strings.Replace(valid, "check", `\ud800`, 1), strings.Replace(valid, "check", `\udc00`, 1),
		strings.Replace(valid, "revision", "Revision", 1),
		strings.Replace(valid, `"revision":null,`, "", 1),
		strings.Replace(valid, `"source":"check"`, `"source":"one","so\u0075rce":"two"`, 1),
		strings.Replace(valid, `"source":"check"`, `"source":"check","other":false`, 1),
		strings.Replace(valid, "check", string([]byte{0xff}), 1),
	} {
		var dst request
		if err := DecodeLearningRequest(strings.NewReader(input), &dst); err == nil {
			t.Fatalf("invalid learning object accepted (length %d)", len(input))
		}
	}
}

func TestLearningCanonicalJSON(t *testing.T) {
	in := json.RawMessage(`{"z":[{"b":9007199254740993,"a":false},null],"a":"<&"}`)
	const want = `{"a":"\u003c\u0026","z":[{"a":false,"b":9007199254740993},null]}`
	got, err := CanonicalLearningJSON(in)
	if err != nil || string(got) != want {
		t.Fatalf("canonical %s, %v", got, err)
	}
	for _, size := range []int{MaxLearningBytes, MaxLearningBytes + 1} {
		obj := map[string]string{"v": strings.Repeat("a", size-len(`{"v":""}`))}
		data, err := CanonicalLearningJSON(obj)
		if size == MaxLearningBytes && (err != nil || len(data) != size) || size > MaxLearningBytes && err == nil {
			t.Fatalf("%d bytes: %d, %v", size, len(data), err)
		}
	}
}

func TestLearningEnvelopePreservesNativeDecoderSemantics(t *testing.T) {
	type saved struct {
		Request string `json:"request"`
	}
	source := `{"request":"` + strings.Repeat("x", MaxLearningBytes) + `"}`
	if err := DecodeLearningRequest(strings.NewReader(source), new(saved)); err == nil {
		t.Fatal("native request limit changed")
	}
	var have saved
	if err := DecodeLearningEnvelope(strings.NewReader(source), &have, len(source)); err != nil || len(have.Request) != MaxLearningBytes {
		t.Fatalf("larger wrapper: %v", err)
	}
	for _, bad := range []string{`{"request":"one","request":"two"}`, `{"Request":"alias"}`, `{"request":"\ud800"}`, `{"extra":1}`, `{"request":null}`} {
		if err := DecodeLearningEnvelope(strings.NewReader(bad), new(saved), MaxLearningBytes*2); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

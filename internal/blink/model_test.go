package blink

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func syntheticBundle(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	rules, err := os.ReadFile("testdata/tokenizer.json")
	if err != nil {
		t.Fatal(err)
	}
	tok, err := parseTokenizer(rules, 0)
	if err != nil {
		t.Fatal(err)
	}
	rows := tok.rows
	header := fmt.Sprintf(`{"embeddings":{"dtype":"I8","shape":[%d,256],"data_offsets":[0,%d]}}`, rows, rows*Dimension)
	header += strings.Repeat(" ", (8-len(header)%8)%8)
	weights := binary.LittleEndian.AppendUint64(nil, uint64(len(header)))
	weights = append(weights, header...)
	for i := range rows {
		for j := range Dimension {
			weights = append(weights, byte((i*17+j*7)%251-125))
		}
	}
	for name, data := range map[string][]byte{"config.json": []byte(`{"normalize":true,"embedding_dtype":"int8","max_length":null}`), "tokenizer.json": rules, "model.safetensors": weights} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestModel2VecGoldens(t *testing.T) {
	checkGoldens(t, syntheticBundle(t), "testdata/synthetic.json")
}

func TestReleaseGoldens(t *testing.T) {
	dir := os.Getenv("BIGBRAIN_BLINK_BUNDLE")
	if dir == "" {
		t.Skip("set BIGBRAIN_BLINK_BUNDLE to the verified Blink release")
	}
	checkGoldens(t, dir, "testdata/blink.json")
}

func TestEnglishReleaseGoldens(t *testing.T) {
	dir := os.Getenv("BIGBRAIN_BLINK_ENGLISH_BUNDLE")
	if dir == "" {
		t.Skip("set BIGBRAIN_BLINK_ENGLISH_BUNDLE to the verified English release")
	}
	checkGoldens(t, dir, "testdata/blink-english.json")
}

func TestCodeReleaseGoldens(t *testing.T) {
	dir := os.Getenv("BIGBRAIN_BLINK_CODE_BUNDLE")
	if dir == "" {
		t.Skip("set BIGBRAIN_BLINK_CODE_BUNDLE to the verified code release")
	}
	checkGoldens(t, dir, "testdata/blink-code.json")
}

func TestPotionBase8MRejected(t *testing.T) {
	dir := os.Getenv("BIGBRAIN_POTION_BASE_8M_BUNDLE")
	if dir == "" {
		t.Skip("set BIGBRAIN_POTION_BASE_8M_BUNDLE to the pinned Potion Base 8M release")
	}
	// Load stops at config.json. Verify the complete negative control first.
	// minishlab/potion-base-8M at bf8b056651a2c21b8d2565580b8569da283cab23
	for _, file := range []struct {
		name string
		size int64
		sum  string
	}{
		{"config.json", 202, "2a6ac0e9aaa356a68a5688070db78fc3a464fefe85d2f06a1905ce3718687553"},
		{"tokenizer.json", 683666, "e67e803f624fb4d67dea1c730d06e1067e1b14d830e2c2202569e3ef0f70bb50"},
		{"model.safetensors", 30236760, "f65d0f325faadc1e121c319e2faa41170d3fa07d8c89abd48ca5358d9a223de2"},
	} {
		data, err := readFile(filepath.Join(dir, file.name), file.size)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(data)); int64(len(data)) != file.size || got != file.sum {
			t.Fatalf("%s: got %d bytes and SHA-256 %s, want %d bytes and %s", file.name, len(data), got, file.size, file.sum)
		}
	}
	model, err := Load(dir)
	if model != nil || err == nil || !strings.Contains(err.Error(), "config.json: expected normalized int8 embeddings") {
		t.Fatalf("expected Potion rejection at the int8 config check, got model present=%t, err=%v", model != nil, err)
	}
}

func TestPlainBertWordPiece(t *testing.T) {
	// The median token is three UTF-8 bytes and one scalar.
	rules := []byte(`{"version":"1.0","normalizer":{"type":"BertNormalizer","clean_text":true,"handle_chinese_chars":true,"lowercase":true},
		"pre_tokenizer":{"type":"BertPreTokenizer"},"model":{"type":"WordPiece","unk_token":"[UNK]","continuing_subword_prefix":"##",
		"max_input_chars_per_word":100,"vocab":{"[UNK]":0,"a":1,"##a":2,"東":3,"京":4,"海":5,"?":6}}}`)
	tok, err := parseTokenizer(rules, 8192)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		text string
		want []int
	}{
		{strings.Repeat("a", 100), append([]int{1}, slices.Repeat([]int{2}, 99)...)},
		{strings.Repeat("a", 101) + "?", []int{6}},
		{"東京", []int{3, 4}},
		{strings.Repeat("?", 8191) + " x a", slices.Repeat([]int{6}, 8191)},
	} {
		checkIDs(t, tok.ids(tc.text), tc.want)
	}
	tok.maxTokens = 2
	if got := tok.ids(strings.Repeat("\u00a0", 5) + "?a"); !slices.Equal(got, []int{6}) {
		t.Fatalf("six-scalar pre-cap: got %v", got)
	}
}

func checkGoldens(t *testing.T, dir, path string) {
	t.Helper()
	model, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Cases []struct {
			Name, Text string
			MaxLength  *int `json:"max_length"`
			IDs        []int
			F32LE      []byte
		}
	}
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	if len(golden.Cases) == 0 {
		t.Fatal("empty golden file")
	}
	for _, c := range golden.Cases {
		t.Run(c.Name, func(t *testing.T) {
			m := *model
			if c.MaxLength != nil {
				data, err := os.ReadFile(filepath.Join(dir, "tokenizer.json"))
				if err != nil {
					t.Fatal(err)
				}
				m.tokenizer, err = parseTokenizer(data, *c.MaxLength)
				if err != nil {
					t.Fatal(err)
				}
			}
			checkIDs(t, m.tokenizer.ids(c.Text), c.IDs)
			got, usable := m.Encode(c.Text)
			if len(c.F32LE) != 4*len(got) {
				t.Fatalf("reference has %d bytes", len(c.F32LE))
			}
			any := false
			for i, v := range got {
				want := math.Float32frombits(binary.LittleEndian.Uint32(c.F32LE[i*4:]))
				if diff := math.Abs(float64(v) - float64(want)); !(diff <= 1e-6) {
					t.Fatalf("coordinate %d = %g, reference %g", i, v, want)
				}
				any = any || want != 0
			}
			if any != usable {
				t.Fatalf("vector availability = %v, want %v", usable, any)
			}
		})
	}
}

func checkIDs(t *testing.T, got, want []int) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d token IDs, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("token %d: got ID %d, want %d", i, got[i], want[i])
		}
	}
}

func TestBundleIdentityAndMalformedFiles(t *testing.T) {
	dir := syntheticBundle(t)
	m, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"config.json", "tokenizer.json", "model.safetensors"} {
		path := filepath.Join(dir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if name == "model.safetensors" {
			data[len(data)-1] ^= 1
		} else {
			data = append(data, '\n')
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		changed, err := Load(dir)
		if err != nil || changed.Fingerprint == m.Fingerprint {
			t.Fatalf("%s fingerprint failed: %v", name, err)
		}
		m = changed
		if err := os.WriteFile(path, data[:len(data)/2], 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), name) {
			t.Fatalf("%s malformed diagnostic: %v", name, err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

// Outputs from tokenizers 0.23.3 BertNormalizer with strip_accents=true,
// lowercase=false. The long run crosses Go NFD's stream-safe boundary.
func TestBertAccentNormalization(t *testing.T) {
	cases := map[string]string{
		"á\u0327": "a", "İ": "I", "각": "\u1100\u1161\u11a8",
		"\U000105c9": "\U000105c9",
		"α\U0001d16d" + strings.Repeat("\u0301", 40) + "\u302e": "α\u302e\U0001d16d",
	}
	for text, want := range cases {
		if got := stripAccents(text); got != want {
			t.Errorf("%q → %q, want %q", text, got, want)
		}
	}
}

// With accent stripping disabled, U+0130 expands before the fixed-length
// split. Greek sigma lowercases independently of its position in the word.
func TestScalarLowercaseWithoutAccentStripping(t *testing.T) {
	tok := tokenizer{
		lowercase: true, chunk: 2, maxWord: 100, longestPiece: 2,
		vocab: map[string]int{"οσ": 1, "ος": 2, "i\u0307": 3, "x": 4},
	}
	if got, want := tok.ids("ΟΣ İX"), []int{1, 3, 4}; !slices.Equal(got, want) {
		t.Fatalf("scalar lowercase IDs = %v, want %v", got, want)
	}
}

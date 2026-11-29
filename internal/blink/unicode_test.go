package blink

import (
	"crypto/sha256"
	"fmt"
	"io"
	"testing"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// blink_unicode --scalar-records | sha256sum. The Go version selects which
// x/text NFD and combining-class tables are compiled. Check every scalar's
// accent-stripped output, combining class, categories and lowercase mapping.
func TestBertUnicodeData(t *testing.T) {
	const want = "366b3000210f68717b7d567911c67ab980442ce520f131a0dfb972256099039c"
	h := sha256.New()
	for r := rune(0); r <= utf8.MaxRune; r++ {
		if !utf8.ValidRune(r) {
			continue
		}
		var flags byte
		for i, table := range [...]*unicode.RangeTable{blinkSpace, blinkControl, blinkNonspacingMark, blinkPunctuation} {
			if unicode.Is(table, r) {
				flags |= 1 << i
			}
		}
		text := string(r)
		var class uint8
		if unicode.Is(assigned9, r) {
			class = norm.NFD.PropertiesString(text).CCC()
		}
		first, second := lowerScalar(r)
		lower := string(first)
		if second != 0 {
			lower += string(second)
		}
		stripped := stripAccents(text)
		h.Write([]byte{flags, class, byte(len(lower)), byte(len(stripped))})
		io.WriteString(h, lower)
		io.WriteString(h, stripped)
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != want {
		t.Fatalf("scalar records with x/text NFD %s: %s, want %s", norm.Version, got, want)
	}
}

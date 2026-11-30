package modelcatalog

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"

	"github.com/ewertonls/bigbrain/internal/blink"
)

func TestEnglishBundleLocalIdentity(t *testing.T) {
	checkBundleLocalIdentity(t, "BIGBRAIN_BLINK_ENGLISH_BUNDLE", english)
}

func TestCodeBundleLocalIdentity(t *testing.T) {
	checkBundleLocalIdentity(t, "BIGBRAIN_BLINK_CODE_BUNDLE", codeBlink)
}

func checkBundleLocalIdentity(t *testing.T, env string, want entry) {
	t.Helper()
	dir := os.Getenv(env)
	if dir == "" {
		t.Skipf("set %s to the verified %s release", env, want.ID)
	}
	model, err := blink.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	identity, cutoff := LocalIdentity(model.FileHashes), LocalCutoff(model.FileHashes)
	if identity == nil || identity.ID != want.ID || identity.Revision != want.Revision || cutoff == nil || *cutoff != want.DefaultMinCosine {
		t.Fatalf("expected local bundle to resolve to %s@%s with cutoff %g", want.ID, want.Revision, want.DefaultMinCosine)
	}
}

func TestLocalCutoffNeedsAnUnambiguousRelease(t *testing.T) {
	var hashes [len(filenames)][sha256.Size]byte
	for i, file := range multilingual.files {
		if _, err := hex.Decode(hashes[i][:], []byte(file.hash)); err != nil {
			t.Fatal(err)
		}
	}
	if got := LocalCutoff(hashes); got == nil || *got != MultilingualMinCosine {
		t.Fatal("known release did not get its catalog cutoff")
	}
	for i := range hashes {
		modified := hashes
		modified[i][0] ^= 1
		if LocalCutoff(modified) != nil {
			t.Fatal("accepted changed", filenames[i])
		}
	}
	saved := builtins
	t.Cleanup(func() { builtins = saved })
	other := multilingual
	other.Revision = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	other.DefaultMinCosine = .35
	builtins = []entry{multilingual, other}
	if LocalCutoff(hashes) != nil {
		t.Fatal("assigned a revision-specific cutoff from an ambiguous local path")
	}
	bundle, err := New(t.TempDir()).Resolve(other.ID, other.Revision)
	if err != nil {
		t.Fatal(err)
	}
	model, err := bundle.Inspect()
	if err != nil {
		t.Fatal(err)
	}
	if model.DefaultMinCosine != other.DefaultMinCosine {
		t.Fatalf("named revision cutoff = %v, want %v", model.DefaultMinCosine, other.DefaultMinCosine)
	}
}

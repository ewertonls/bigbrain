package main

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ewertonls/bigbrain/internal/blink"
	"github.com/ewertonls/bigbrain/internal/protocol"
	bolt "go.etcd.io/bbolt"
)

// Run with two actual CLI binaries and the same bundle on both sides of the
// upgrade. Both the release and the small oracle fixture contain these rows.
func TestBlinkCLIEncoderUpgrade(t *testing.T) {
	current := os.Getenv("BIGBRAIN_BLINK_CLI")
	if current == "" {
		t.Skip("set BIGBRAIN_BLINK_CLI and BIGBRAIN_EMBEDDINGS")
	}
	for _, tc := range []struct {
		name, env   string
		sameEncoder bool
	}{
		{"encoder-v2", "BIGBRAIN_BLINK_LEGACY_CLI", false},
		{"single-slot-v4", "BIGBRAIN_BLINK_SINGLE_CACHE_CLI", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			previous := os.Getenv(tc.env)
			if previous == "" {
				t.Skip("set " + tc.env + " to the previous CLI")
			}
			testBlinkUpgrade(t, previous, current, tc.sameEncoder)
		})
	}
}

func testBlinkUpgrade(t *testing.T, legacy, current string, sameEncoder bool) {
	t.Setenv("BIGBRAIN_VECTOR_INDEX", "")
	// The small encoder oracle is an uncataloged bundle.
	t.Setenv("BIGBRAIN_VECTOR_MIN_COSINE", "0.15")
	const empty = sha256.Size + 4 // content/encoder key and CRC
	const full = empty + 4*blink.Dimension
	probes := []struct {
		text               string
		oldBytes, newBytes int
	}{
		{"cache Ɤ queue", full, full},
		{"꟝", empty, full},
		{"[UNK]", empty, empty},
	}
	seed := func(c cli) []string {
		ids := make([]string, 0, len(probes))
		for _, probe := range probes {
			ids = append(ids, write(c, recordArgs(probe.text, probe.text, "upgrade probe", "--global")...).ID)
		}
		return ids
	}
	search := func(c cli, ids []string, namespaced bool) ([][]byte, int) {
		t.Helper()
		got := decode[protocol.QueryResult](c.run("query", "--global", "--mode", "hybrid", "--text", probes[0].text))
		if got.Fallback != "" || len(got.Matches) == 0 || got.Matches[0].ID != ids[0] {
			t.Fatalf("hybrid query with %s: %+v", c.bin, got)
		}
		shutdown(c)
		// Read what the daemon actually persisted, including zero entries.
		db, err := bolt.Open(filepath.Join(c.db, "memory.lbug.vectors"), 0600, &bolt.Options{ReadOnly: true, Timeout: time.Second})
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var entries [][]byte
		var txID int
		err = db.View(func(tx *bolt.Tx) error {
			txID = tx.ID()
			bucket := tx.Bucket([]byte("global"))
			if namespaced {
				if sameEncoder && bucket != nil && bucket.Stats().KeyN != 0 {
					t.Fatal("verified rows remained in the previous cache after migration")
				}
				root := tx.Bucket([]byte("\x00vectors-v2"))
				if root == nil || root.Bucket([]byte("global")) == nil {
					t.Fatal("missing global namespaces")
				}
				spaces := root.Bucket([]byte("global"))
				fp, _ := spaces.Cursor().First()
				if len(fp) != sha256.Size || spaces.Stats().BucketN != 2 {
					t.Fatal("expected one encoder namespace after upgrade")
				}
				bucket = spaces.Bucket(fp)
			}
			if bucket == nil {
				t.Fatal("missing global cache")
			}
			for _, id := range ids {
				entries = append(entries, slices.Clone(bucket.Get([]byte(id))))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return entries, txID
	}

	old := cli{bin: legacy, db: filepath.Join(t.TempDir(), "db")}
	t.Cleanup(func() { old.run("shutdown") })
	ids := seed(old)
	before, _ := search(old, ids, false)
	upgrade := cli{bin: current, db: old.db}
	after, afterTx := search(upgrade, ids, true)
	restarted, restartTx := search(upgrade, ids, true)
	cold := cli{bin: current, db: filepath.Join(t.TempDir(), "db")}
	t.Cleanup(func() { cold.run("shutdown") })
	fresh, _ := search(cold, seed(cold), true)

	for i, probe := range probes {
		oldSize := probe.oldBytes
		if sameEncoder {
			oldSize = probe.newBytes
		}
		if len(before[i]) != oldSize || len(after[i]) != probe.newBytes {
			t.Fatalf("%q: legacy/upgrade entry lengths %d/%d, want %d/%d", probe.text, len(before[i]), len(after[i]), oldSize, probe.newBytes)
		}
		if sameEncoder && !bytes.Equal(before[i], after[i]) {
			t.Fatalf("%q: migration changed a matching vector", probe.text)
		}
		if !sameEncoder && bytes.Equal(before[i][:sha256.Size], after[i][:sha256.Size]) {
			t.Fatalf("%q reused the obsolete encoder key", probe.text)
		}
		if !bytes.Equal(after[i], fresh[i]) || !bytes.Equal(restarted[i], fresh[i]) {
			t.Fatalf("%q: upgraded or restarted coordinates differ from a cold index", probe.text)
		}
	}
	if restartTx != afterTx {
		t.Fatalf("restarted search rewrote the warm cache: transaction %d -> %d", afterTx, restartTx)
	}
}

package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"maps"
	"math"
	"os"
	"slices"
	"time"

	"github.com/ewertonls/bigbrain/internal/protocol"
	bolt "go.etcd.io/bbolt"
)

const (
	vectorBatchSize     = 64
	maxVectorNamespaces = 4
	// Legacy buckets are named "global" or "project:<id>".
	vectorCacheRoot = "\x00vectors-v2"
	// A valid Memory ID cannot contain NUL. Revisions share encoder
	// retention but never participate in Memory's orphan sweep.
	revisionVectorBucket = "\x00knowledge-heads"
)

func (s *Store) openVectorCache() error {
	if s.cache != nil {
		return nil
	}
	db, err := bolt.Open(s.cachePath, 0600, &bolt.Options{Timeout: time.Second})
	if err == nil {
		s.cache = db
	}
	return err
}

// Each scope owns its retained encoder namespaces. Earlier releases wrote
// one slot per ID directly in the top-level scope bucket.
type vectorBuckets struct {
	namespaces *bolt.Bucket
	legacy     *bolt.Bucket
}

func vectorsForScope(tx *bolt.Tx, scope string) vectorBuckets {
	b := vectorBuckets{legacy: tx.Bucket([]byte(scope))}
	if root := tx.Bucket([]byte(vectorCacheRoot)); root != nil {
		b.namespaces = root.Bucket([]byte(scope))
	}
	return b
}

func (b vectorBuckets) namespace(model *encoder) *bolt.Bucket {
	if b.namespaces == nil {
		return nil
	}
	return b.namespaces.Bucket(model.fingerprint[:])
}

// Evict by creation order. Reads (including a first query after restart)
// never update a timestamp or displace another encoder.
func writableNamespace(tx *bolt.Tx, scope string, model *encoder) (*bolt.Bucket, error) {
	root, err := tx.CreateBucketIfNotExists([]byte(vectorCacheRoot))
	if err != nil {
		return nil, err
	}
	spaces, err := root.CreateBucketIfNotExists([]byte(scope))
	if err != nil {
		return nil, err
	}
	if current := spaces.Bucket(model.fingerprint[:]); current != nil {
		return current, nil
	}
	var count int
	var oldest []byte
	var first uint64
	err = spaces.ForEachBucket(func(fp []byte) error {
		order := spaces.Bucket(fp).Sequence()
		if oldest == nil || order < first {
			oldest, first = bytes.Clone(fp), order
		}
		count++
		return nil
	})
	if err != nil {
		return nil, err
	}
	if count >= maxVectorNamespaces {
		if err := spaces.DeleteBucket(oldest); err != nil {
			return nil, err
		}
	}
	order, err := spaces.NextSequence()
	if err != nil {
		return nil, err
	}
	bucket, err := spaces.CreateBucket(model.fingerprint[:])
	if err != nil {
		return nil, err
	}
	return bucket, bucket.SetSequence(order)
}

func deleteVectorIDs(bucket *bolt.Bucket, ids []string) error {
	if bucket != nil {
		for _, id := range ids {
			if err := bucket.Delete([]byte(id)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b vectorBuckets) deleteLegacy(ids []string) error {
	return deleteVectorIDs(b.legacy, ids)
}

func (b vectorBuckets) delete(ids []string) error {
	if err := b.deleteLegacy(ids); err != nil {
		return err
	}
	if b.namespaces == nil {
		return nil
	}
	return b.namespaces.ForEachBucket(func(fp []byte) error { return deleteVectorIDs(b.namespaces.Bucket(fp), ids) })
}

func (s *Store) updateExistingVectorCache(update func(*bolt.Tx) error) error {
	if s.cache == nil {
		if _, err := os.Stat(s.cachePath); errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err := s.openVectorCache(); err != nil {
			return err
		}
	}
	return s.cache.Update(update)
}

func (s *Store) removeVector(scope, id string) error {
	return s.updateExistingVectorCache(func(tx *bolt.Tx) error {
		return vectorsForScope(tx, scope).delete([]string{id})
	})
}

func vectorKey(model *encoder, doc *indexedMemory) [sha256.Size]byte {
	return vectorTextKey(model, doc.Text)
}

func vectorTextKey(model *encoder, text string) [sha256.Size]byte {
	h := sha256.New()
	h.Write(model.fingerprint[:])
	h.Write([]byte(text))
	return [sha256.Size]byte(h.Sum(nil))
}

// A header with no coordinates records text that has no usable embedding.
// Include a checksum so a damaged coordinate never contributes to scoring.
func packVector(key [sha256.Size]byte, vector []float32) []byte {
	data := make([]byte, sha256.Size, sha256.Size+4+4*len(vector))
	copy(data, key[:])
	for _, n := range vector {
		data = binary.LittleEndian.AppendUint32(data, math.Float32bits(n))
	}
	return binary.LittleEndian.AppendUint32(data, crc32.ChecksumIEEE(data))
}

func validVectorChecksum(data []byte) bool {
	if len(data) < sha256.Size+crc32.Size {
		return false
	}
	end := len(data) - crc32.Size
	return crc32.ChecksumIEEE(data[:end]) == binary.LittleEndian.Uint32(data[end:])
}

func hasDamagedVector(bucket *bolt.Bucket, key []byte) bool {
	if bucket == nil {
		return false
	}
	data := bucket.Get(key)
	return data != nil && !validVectorChecksum(data)
}

func unpackVector(data []byte, key [sha256.Size]byte, dim int) ([]float32, bool) {
	const header = sha256.Size + 4
	if len(data) != header && len(data) != header+4*dim {
		return nil, false
	}
	if !bytes.Equal(data[:sha256.Size], key[:]) || !validVectorChecksum(data) {
		return nil, false
	}
	if len(data) == header {
		return nil, true
	}
	vector := make([]float32, dim)
	for i := range vector {
		vector[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[sha256.Size+i*4:]))
	}
	return vector, true
}

func readVector(bucket *bolt.Bucket, id string, key [sha256.Size]byte, dim int) ([]float32, bool) {
	if bucket == nil {
		return nil, false
	}
	return unpackVector(bucket.Get([]byte(id)), key, dim)
}

func (s *Store) indexVectors(ctx context.Context, idx *scopeIndex, model *encoder, report func(protocol.IndexProgress)) error {
	if idx.indexedBy == model {
		return nil
	}
	if err := s.openVectorCache(); err != nil {
		return err
	}
	// A canceled load must never leave a partially ready index.
	idx.indexedBy, idx.embeddedDocs = nil, 0
	var migrate, pending, damagedDuplicates []string
	orphaned := make(map[string]struct{})
	err := s.cache.View(func(tx *bolt.Tx) error {
		b := vectorsForScope(tx, idx.scope)
		current := b.namespace(model)
		for id, doc := range idx.docs {
			if err := ctx.Err(); err != nil {
				return err
			}
			key := vectorKey(model, doc)
			vector, ok := readVector(current, id, key, model.dim)
			if !ok {
				if vector, ok = readVector(b.legacy, id, key, model.dim); ok {
					migrate = append(migrate, id)
				} else {
					pending = append(pending, id)
				}
			} else if hasDamagedVector(b.legacy, []byte(id)) {
				// Older builds may already have rebuilt this ID but left the damaged slot.
				damagedDuplicates = append(damagedDuplicates, id)
			}
			doc.vector = vector
			if len(vector) != 0 {
				idx.embeddedDocs++
			}
		}
		// Only graph-visible IDs become candidates. Clean up leftovers from
		// interrupted graph deletions as their namespaces are visited.
		for _, bucket := range []*bolt.Bucket{current, b.legacy} {
			if bucket == nil {
				continue
			}
			err := bucket.ForEach(func(k, v []byte) error {
				if v != nil && idx.docs[string(k)] == nil {
					orphaned[string(k)] = struct{}{}
				}
				return ctx.Err()
			})
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	for _, phase := range []struct {
		name   string
		ids    []string
		remove func(vectorBuckets, []string) error
	}{
		{"invalidation", slices.Collect(maps.Keys(orphaned)), vectorBuckets.delete},
		{"invalidation", damagedDuplicates, vectorBuckets.deleteLegacy},
		{"migration", migrate, nil},
		{"recalculation", pending, nil},
	} {
		if len(phase.ids) == 0 {
			continue
		}
		update := protocol.IndexProgress{Phase: phase.name, Scope: idx.scope, Total: len(phase.ids)}
		if report != nil {
			report(update)
		}
		for batch := range slices.Chunk(phase.ids, vectorBatchSize) {
			err := s.cache.Update(func(tx *bolt.Tx) error {
				if err := ctx.Err(); err != nil {
					return err
				}
				if phase.remove != nil {
					if err := phase.remove(vectorsForScope(tx, idx.scope), batch); err != nil {
						return err
					}
					return ctx.Err()
				}
				return writeVectorBatch(ctx, tx, idx, model, phase.name, batch)
			})
			if err != nil {
				return err
			}
			update.Completed += len(batch)
			if report != nil {
				report(update)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	idx.indexedBy = model
	return nil
}

// Only the current fingerprint is written. Namespace creation and any eviction
// commit together with the first batch of actual entries.
func writeVectorBatch(ctx context.Context, tx *bolt.Tx, idx *scopeIndex, model *encoder, phase string, ids []string) error {
	b := vectorsForScope(tx, idx.scope)
	dest, err := writableNamespace(tx, idx.scope, model)
	if err != nil {
		return err
	}
	for _, id := range ids {
		key := []byte(id)
		if phase == "migration" {
			// Transfer the verified bytes and release the legacy slot atomically.
			if err := dest.Put(key, bytes.Clone(b.legacy.Get(key))); err != nil {
				return err
			}
			if err := b.legacy.Delete(key); err != nil {
				return err
			}
		} else {
			doc := idx.docs[id]
			doc.vector = model.encode(doc.Text)
			if len(doc.vector) != 0 {
				idx.embeddedDocs++
			}
			if err := dest.Put(key, packVector(vectorKey(model, doc), doc.vector)); err != nil {
				return err
			}
			if hasDamagedVector(b.legacy, key) {
				if err := b.legacy.Delete(key); err != nil {
					return err
				}
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	return nil
}

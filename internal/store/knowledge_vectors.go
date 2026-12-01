package store

import (
	"crypto/sha256"

	"github.com/ewertonls/bigbrain/internal/protocol"
	bolt "go.etcd.io/bbolt"
)

func (s *Store) removeKnowledgeVector(scope, family string) error {
	return s.updateExistingVectorCache(func(tx *bolt.Tx) error {
		spaces := vectorsForScope(tx, scope).namespaces
		if spaces == nil {
			return nil
		}
		return spaces.ForEachBucket(func(fp []byte) error {
			return deleteVectorIDs(spaces.Bucket(fp).Bucket([]byte(revisionVectorBucket)), []string{family})
		})
	})
}

// Only the graph selects a visible head and supplies its current statement.
// A family needs one slot per encoder. The text digest allows metadata-only
// revisions to reuse coordinates and rejects old coordinates after a change.
func (s *Store) knowledgeVectors(page []protocol.KnowledgeReadResult, model *encoder) [][]float32 {
	vectors := make([][]float32, len(page))
	keys := make([][sha256.Size]byte, len(page))
	hit := make([]bool, len(page))
	for i, k := range page {
		keys[i] = vectorTextKey(model, k.Revision.Statement)
	}
	if s.cache != nil {
		_ = s.cache.View(func(tx *bolt.Tx) error {
			for i, k := range page {
				v := k.Revision
				ns := vectorsForScope(tx, v.Scope).namespace(model)
				if ns != nil {
					vectors[i], hit[i] = readVector(ns.Bucket([]byte(revisionVectorBucket)), v.KnowledgeID, keys[i], model.dim)
				}
			}
			return nil
		})
	}
	var missing []int
	for i, k := range page {
		if !hit[i] && k.Revision.Statement != "" {
			vectors[i] = model.encode(k.Revision.Statement)
			missing = append(missing, i)
		}
	}
	if len(missing) != 0 && s.cache != nil {
		// Keep the freshly computed coordinates even when persistence fails.
		_ = s.cache.Update(func(tx *bolt.Tx) error {
			for _, i := range missing {
				v := page[i].Revision
				ns, err := writableNamespace(tx, v.Scope, model)
				if err != nil {
					return err
				}
				bucket, err := ns.CreateBucketIfNotExists([]byte(revisionVectorBucket))
				if err != nil {
					return err
				}
				if err := bucket.Put([]byte(v.KnowledgeID), packVector(keys[i], vectors[i])); err != nil {
					return err
				}
			}
			return nil
		})
	}
	return vectors
}

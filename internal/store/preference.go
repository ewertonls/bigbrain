package store

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

var errInvalidStoredPreference = errors.New("invalid stored preference")

type preferenceHead struct {
	id, scope, user, topic string
	revision               int64
}

// The physical uniqueness constraint uses three opaque strings. Lengths
// keep bindings distinct even when user IDs and topics contain delimiters.
func preferenceBinding(scope, user, topic string) string {
	return fmt.Sprintf("%d:%s%d:%s%s", len(scope), scope, len(user), user, topic)
}

func missingPreference() error {
	return protocol.NewError("NOT_FOUND", "Preference unavailable for the selected user and scope.")
}

func stalePreference() error {
	return protocol.NewError("STALE_REVISION", "Refresh the preference and its current revision before writing.")
}

func (s *Store) preferenceHead(scope, user, topic string) (*preferenceHead, error) {
	binding := preferenceBinding(scope, user, topic)
	// A damaged import can keep the binding but lose its metadata, or carry
	// the right metadata under another binding. Neither is a missing default.
	rows, err := s.query(`MATCH (h:PreferenceHead)
WHERE h.binding=$binding OR (h.scope=$scope AND h.user_id=$user AND h.topic=$topic)
RETURN h.binding=$binding AND h.scope=$scope AND h.user_id=$user AND h.topic=$topic,
CASE WHEN size(h.preference_id)<=256 THEN h.preference_id ELSE NULL END,h.revision,
EXISTS { MATCH (v:PreferenceRevision {scope:$scope,user_id:$user,topic:$topic})
 WHERE v.preference_id<>h.preference_id } LIMIT 2;`,
		map[string]any{"binding": binding, "scope": scope, "user": user, "topic": topic})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		// A revision without its head is a broken binding. Using a global
		// value here could override a surviving private declaration.
		orphans, err := s.query(`MATCH (v:PreferenceRevision {scope:$scope,user_id:$user,topic:$topic}) RETURN true LIMIT 1;`, map[string]any{"scope": scope, "user": user, "topic": topic})
		if err != nil {
			return nil, err
		}
		if len(orphans) > 0 {
			return nil, errInvalidStoredPreference
		}
		return nil, nil
	}
	row := rows[0]
	family, validID := row[1].(string)
	ordinal, validRevision := row[2].(int64)
	if len(rows) != 1 || row[0] != true || !validID || family == "" || len(family) > 256 || !validRevision || ordinal < 1 || row[3] != false {
		return nil, errInvalidStoredPreference
	}
	head := &preferenceHead{id: family, scope: scope, user: user, topic: topic, revision: ordinal}
	return head, s.verifyPreferenceHistory(head)
}

// A missing middle ordinal would detach its write receipt from erasure. Check
// the full ordinal interval and one creation receipt per physical revision,
// without loading earlier declarations, source strings or conditions.
func (s *Store) verifyPreferenceHistory(h *preferenceHead) error {
	rows, err := s.query(`MATCH(v:PreferenceRevision {scope:$scope,user_id:$user,preference_id:$family})
OPTIONAL MATCH (r:Receipt {scope:$scope,operation:'preference-declare-v1',deleted:false}) WHERE r.result_id=v.id
RETURN count(DISTINCT v.id),count(DISTINCT v.revision),min(v.revision),max(v.revision),
count(DISTINCT CASE WHEN v.topic=$topic AND size(v.id)<=256 AND size(v.id)>0
 AND ((v.revision=1 AND v.id=$family) OR (v.revision>1 AND v.id<>$family))
 AND size(r.key)>0 AND size(r.key)<=256 AND size(r.fingerprint)=64 THEN v.id ELSE NULL END),
count(DISTINCT r.key);`, map[string]any{"scope": h.scope, "user": h.user, "family": h.id, "topic": h.topic})
	if err != nil {
		return err
	}
	if len(rows) != 1 {
		return errInvalidStoredPreference
	}
	r := rows[0]
	if r[0] != h.revision || r[1] != h.revision || r[2] != int64(1) || r[3] != h.revision || r[4] != h.revision || r[5] != h.revision {
		return errInvalidStoredPreference
	}
	return nil
}

func (s *Store) preferenceAt(h *preferenceHead, ordinal int64) (*protocol.PreferenceRevision, error) {
	rows, err := s.query(`MATCH(v:PreferenceRevision{scope:$scope,user_id:$user,preference_id:$family,revision:$ordinal})
RETURN v.topic=$topic,CASE WHEN size(v.payload)<=$size THEN v.payload ELSE NULL END LIMIT 2;`,
		map[string]any{"scope": h.scope, "user": h.user, "family": h.id, "topic": h.topic, "ordinal": ordinal, "size": int64(protocol.MaxLearningBytes)})
	if err != nil {
		return nil, err
	}
	if len(rows) != 1 {
		return nil, errInvalidStoredPreference
	}
	row := rows[0]
	text, okPayload := row[1].(string)
	var p protocol.PreferenceRevision
	if row[0] != true || !okPayload ||
		protocol.DecodeLearningRequest(strings.NewReader(text), &p) != nil || p.ID != h.id || p.Revision != ordinal || p.Scope != h.scope || p.UserID != h.user || p.Topic != h.topic {
		return nil, errInvalidStoredPreference
	}
	if p.Validate() != nil {
		return nil, errInvalidStoredPreference
	}
	return &p, nil
}

func (s *Store) preferenceFor(scope, user, topic string) (*protocol.PreferenceRevision, error) {
	head, err := s.preferenceHead(scope, user, topic)
	if err != nil || head == nil {
		return nil, err
	}
	return s.preferenceAt(head, head.revision)
}

func (s *Store) DeclarePreference(r protocol.PreferenceDeclareRequest) (protocol.WriteResult, error) {
	if err := r.Validate(); err != nil {
		return protocol.WriteResult{}, err
	}
	body, err := protocol.CanonicalLearningJSON(r)
	if err != nil {
		return protocol.WriteResult{}, err
	}
	return s.write("preference-declare-v1", r.Scope, r.Key, "", body, func(id string) error {
		h, err := s.preferenceHead(r.Scope, r.UserID, r.Topic)
		if err != nil {
			return err
		}
		family := id
		if r.ExpectedRevision == 0 {
			if h != nil {
				return stalePreference()
			}
		} else {
			if h == nil || h.id != r.PreferenceID {
				return missingPreference()
			}
			if h.revision != r.ExpectedRevision || h.revision == math.MaxInt64 {
				return stalePreference()
			}
			if _, err := s.preferenceAt(h, h.revision); err != nil {
				return err
			}
			family = h.id
		}
		ordinal := r.ExpectedRevision + 1
		v := protocol.PreferenceRevision{ID: family, Revision: ordinal, Scope: r.Scope, UserID: r.UserID, Topic: r.Topic, Value: r.Value, Origin: r.Origin, Source: r.Source, AppliesWhen: r.AppliesWhen, ExcludedWhen: r.ExcludedWhen}
		raw, err := protocol.CanonicalLearningJSON(v)
		if err != nil {
			return err
		}
		// MERGE is safe after the explicit version check within this writer
		// transaction. Both records and their receipt commit together.
		_, err = s.query(`MERGE (h:PreferenceHead {binding:$binding})
ON CREATE SET h.preference_id=$family,h.scope=$scope,h.user_id=$user,h.topic=$topic
SET h.revision=$ordinal
CREATE (:PreferenceRevision {id:$id,preference_id:$family,scope:$scope,user_id:$user,topic:$topic,revision:$ordinal,payload:$payload});`,
			map[string]any{"binding": preferenceBinding(r.Scope, r.UserID, r.Topic), "id": id, "family": family, "scope": r.Scope, "user": r.UserID, "topic": r.Topic, "ordinal": ordinal, "payload": string(raw)})
		return err
	})
}

func (s *Store) ReadPreference(r protocol.PreferenceReadRequest) (protocol.PreferenceRevision, error) {
	var result protocol.PreferenceRevision
	if err := r.Validate(); err != nil {
		return result, err
	}
	// Revision one is also the stable family handle. Correction receipts
	// are separate immutable handles and always resolve to their own ordinal.
	rows, err := s.query(`MATCH(v:PreferenceRevision {scope:$scope,user_id:$user,id:$handle}) RETURN CASE WHEN size(v.preference_id)<=256 THEN v.preference_id ELSE NULL END,
CASE WHEN size(v.topic)<=256 THEN v.topic ELSE NULL END,v.revision LIMIT 1;`, map[string]any{"scope": r.Scope, "user": r.UserID, "handle": r.PreferenceID})
	if err != nil {
		return result, err
	}
	if len(rows) == 0 {
		return result, missingPreference()
	}
	row := rows[0]
	family, okID := row[0].(string)
	topic, okTopic := row[1].(string)
	ordinal, okOrdinal := row[2].(int64)
	if !okID || family == "" || len(family) > 256 || !okTopic || topic == "" || len(topic) > 256 || !okOrdinal || ordinal < 1 || (r.PreferenceID == family) != (ordinal == 1) {
		return result, errInvalidStoredPreference
	}
	h, err := s.preferenceHead(r.Scope, r.UserID, topic)
	if err != nil {
		return result, err
	}
	if h == nil || h.id != family || ordinal > h.revision {
		return result, errInvalidStoredPreference
	}
	if ordinal == 1 {
		ordinal = h.revision
		if r.Revision != nil {
			ordinal = *r.Revision
		}
	} else if r.Revision != nil && *r.Revision != ordinal {
		return result, missingPreference()
	}
	if ordinal > h.revision {
		return result, missingPreference()
	}
	p, err := s.preferenceAt(h, ordinal)
	if err != nil {
		return result, err
	}
	return *p, nil
}

func (s *Store) DeletePreference(r protocol.PreferenceDeleteRequest) (protocol.WriteResult, error) {
	if err := r.Validate(); err != nil {
		return protocol.WriteResult{}, err
	}
	body, err := protocol.CanonicalLearningJSON(r)
	if err != nil {
		return protocol.WriteResult{}, err
	}
	return s.write("preference-delete-v1", r.Scope, r.Key, r.PreferenceID, body, func(id string) error {
		params := map[string]any{"scope": r.Scope, "user": r.UserID, "family": id}
		const head = "MATCH (h:PreferenceHead {scope:$scope,user_id:$user,preference_id:$family}) "
		rows, err := s.query(head+"RETURN h.revision,CASE WHEN size(h.topic)<=256 THEN h.topic ELSE NULL END LIMIT 2;", params)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return missingPreference()
		}
		if len(rows) != 1 {
			return errInvalidStoredPreference
		}
		if rows[0][0] != r.ExpectedRevision {
			return stalePreference()
		}
		topic, ok := rows[0][1].(string)
		if !ok || topic == "" || len(topic) > 256 {
			return errInvalidStoredPreference
		}
		h := preferenceHead{id: id, scope: r.Scope, user: r.UserID, topic: topic, revision: r.ExpectedRevision}
		if err := s.verifyPreferenceHistory(&h); err != nil {
			return err
		}
		const revisions = "MATCH (v:PreferenceRevision {scope:$scope,user_id:$user,preference_id:$family}) "
		for {
			receipts, err := s.query(revisions+`MATCH (r:Receipt {operation:'preference-declare-v1',scope:$scope})
WHERE r.result_id=v.id RETURN r.key,r.operation,r.scope,r.fingerprint LIMIT 1024;`, params)
			if err != nil {
				return err
			}
			if err := s.tombstoneReceipts(receipts); err != nil {
				return err
			}
			if len(receipts) < 1024 {
				break
			}
		}
		if _, err := s.query(revisions+"DELETE v;", params); err != nil {
			return err
		}
		_, err = s.query(head+"DELETE h;", params)
		return err
	})
}

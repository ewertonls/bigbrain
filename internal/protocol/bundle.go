package protocol

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

type KnowledgeBase struct {
	KnowledgeID      string `json:"knowledge_id"`
	ExpectedRevision int64  `json:"expected_revision"`
}

func (b KnowledgeBase) Validate() error {
	if !validText(b.KnowledgeID, 256) || b.ExpectedRevision < 1 {
		return NewError("INVALID_REQUEST", "Supply the knowledge ID and a positive expected revision for the base.")
	}
	return nil
}

type LearningPrepareRequest struct {
	Scope        string         `json:"scope"`
	ExperienceID string         `json:"experience_id"`
	Base         *KnowledgeBase `json:"base"`
}

func (r LearningPrepareRequest) Validate() error {
	if err := validateProjectScope(r.Scope); err != nil {
		return err
	}
	if !validText(r.ExperienceID, 256) {
		return NewError("INVALID_REQUEST", "Supply an experience ID for the evidence bundle.")
	}
	if r.Base != nil {
		return r.Base.Validate()
	}
	return nil
}

type LearningPrepareResult struct {
	ExperienceID   string            `json:"experience_id"`
	Base           *KnowledgeBase    `json:"base"`
	Records        []json.RawMessage `json:"records"`
	SourceSnapshot string            `json:"source_snapshot"`
	Truncated      bool              `json:"truncated"`
}

type materialRecord struct {
	kind, id string
	revision int64
	body     json.RawMessage
}

// Canonicalize the material projection, including legacy evidence whose
// escaped text can exceed the write limit for a new learning object.
func decodeMaterialRecord(data json.RawMessage, scope string) (materialRecord, error) {
	var rec materialRecord
	if !utf8.Valid(data) || !validLearningEscapes(data) {
		return rec, errors.New("invalid UTF-8 or escaped Unicode in bundle record")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := readLearningValue(dec)
	if err != nil {
		return rec, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return rec, errors.New("trailing data in bundle record")
	}
	obj, ok := v.(map[string]any)
	if !ok || obj["scope"] != scope {
		return rec, errors.New("invalid scoped bundle record")
	}
	rec.kind, _ = obj["kind"].(string)
	rec.id, _ = obj["id"].(string)
	if !validText(rec.kind, 256) || !validText(rec.id, 256) {
		return rec, errors.New("bundle record lacks a valid kind or ID")
	}
	if rev, present := obj["revision"]; present {
		number, ok := rev.(json.Number)
		if !ok {
			return rec, errors.New("invalid bundle record revision")
		}
		rec.revision, err = number.Int64()
		if err != nil || rec.revision < 1 {
			return rec, errors.New("invalid bundle record revision")
		}
	}
	rec.body, err = json.Marshal(obj)
	return rec, err
}

func materialOrder(a, b materialRecord) int {
	return cmp.Or(cmp.Compare(a.kind, b.kind), cmp.Compare(a.id, b.id), cmp.Compare(a.revision, b.revision))
}

// BuildLearningBundle receives the store's scoped material projections. The
// store sets truncated when its own bounded read omits material.
func BuildLearningBundle(request LearningPrepareRequest, records []json.RawMessage, truncated bool) (LearningPrepareResult, error) {
	var out LearningPrepareResult
	if err := request.Validate(); err != nil {
		return out, err
	}
	material := make([]materialRecord, len(records))
	for i, data := range records {
		rec, err := decodeMaterialRecord(data, request.Scope)
		if err != nil {
			return out, err
		}
		material[i] = rec
	}
	slices.SortFunc(material, materialOrder)
	for i := 1; i < len(material); i++ {
		if materialOrder(material[i-1], material[i]) == 0 {
			return out, errors.New("duplicate bundle record identity")
		}
	}

	out.ExperienceID = request.ExperienceID
	if request.Base != nil {
		base := *request.Base
		out.Base = &base
	}
	out.Records = []json.RawMessage{}
	out.SourceSnapshot = strings.Repeat("0", 2*sha256.Size)
	out.Truncated = true
	var frame bytes.Buffer
	if err := Encode(&frame, out, nil); err != nil {
		return LearningPrepareResult{}, err
	}
	remaining := MaxLearningResponseBytes - frame.Len()
	for i, rec := range material {
		cost := len(rec.body)
		if i > 0 {
			cost++ // comma in the records array
		}
		if i == len(material)-1 && !truncated {
			cost++ // a complete response uses "false", one byte more than "true"
		}
		if cost > remaining {
			break
		}
		remaining -= cost
		out.Records = append(out.Records, rec.body)
	}
	out.Truncated = truncated || len(out.Records) < len(material)

	base, err := CanonicalLearningJSON(out.Base)
	if err != nil {
		return LearningPrepareResult{}, err
	}
	input, err := json.Marshal(map[string]any{
		"scope": request.Scope, "experience_id": out.ExperienceID, "base": base,
		"records": out.Records, "truncated": out.Truncated,
	})
	if err != nil {
		return LearningPrepareResult{}, err
	}
	digest := sha256.Sum256(input)
	out.SourceSnapshot = hex.EncodeToString(digest[:])
	return out, nil
}

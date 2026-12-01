package store

import (
	"cmp"
	"slices"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

type adviceMatch struct {
	item                 protocol.AdviceItem
	cosine, graph, score float64
}

func (s *Store) TaskAdvice(r protocol.TaskAdviceRequest) (protocol.TaskAdviceResult, error) {
	return s.adviceWithInputs(r, nil, nil)
}

// TaskAdviceV1 preserves the briefing bytes negotiated by clients predating
// project-owned transfer results, including the original public item budget.
func (s *Store) TaskAdviceV1(r protocol.TaskAdviceRequest) (protocol.TaskAdviceResult, error) {
	return s.taskAdvice(r, adviceInspectionLimit, adviceConflictLimit, nil, nil)
}

func (s *Store) taskAdvice(r protocol.TaskAdviceRequest, inspectionLimit, conflictLimit int, transfers map[string]*protocol.TransferResults, bindings *protocol.ProcedureBindings) (protocol.TaskAdviceResult, error) {
	// Validate the request and minimum packet before accessing a database or
	// loading an optional model.
	if _, err := protocol.BuildTaskAdvice(r, nil, nil); err != nil {
		return protocol.TaskAdviceResult{}, err
	}
	terms := adviceTerms(r.Goal)
	termSet := map[string]bool{}
	for _, w := range terms {
		termSet[w] = true
	}
	model, cutoff, _ := s.vectorModel(r.Scope)
	var goal []float32
	if model != nil {
		goal = model.encode(r.Goal)
	}
	var reasons []string
	if len(goal) == 0 {
		reasons = append(reasons, "RETRIEVAL_FALLBACK")
	}
	var matches []adviceMatch
	var limited bool
	var recommendations int
	for inspected := 0; inspected < inspectionLimit; {
		take := min(adviceBatchSize, inspectionLimit-inspected)
		page, err := s.advicePage(r, terms, inspected, take+1, bindings != nil)
		if err != nil {
			return protocol.TaskAdviceResult{}, err
		}
		batch := page[:min(take, len(page))]
		heads := make([]protocol.KnowledgeReadResult, len(batch))
		for i, c := range batch {
			heads[i], err = s.adviceKnowledge(c)
			if err != nil {
				return protocol.TaskAdviceResult{}, err
			}
		}
		var vectors [][]float32
		if len(goal) > 0 && len(batch) > 0 {
			if inspected == 0 {
				// An unavailable cache can still use the active local encoder.
				_ = s.openVectorCache()
			}
			vectors = s.knowledgeVectors(heads, model)
		}
		for i, c := range batch {
			knowledge := heads[i]
			v := knowledge.Revision
			m := adviceMatch{item: protocol.AdviceItem{KnowledgeID: c.family, Revision: c.ordinal, Scope: c.scope, KnowledgeKind: v.KnowledgeKind,
				Statement: v.Statement, ApprovedSource: v.ApprovedSource, AppliesWhen: v.AppliesWhen, ExcludedWhen: v.ExcludedWhen, VerificationRecipe: v.VerificationRecipe}}
			semantic := false
			if len(goal) > 0 {
				doc := vectors[i]
				if len(doc) == len(goal) {
					var dot float64
					for i, w := range goal {
						dot += float64(w) * float64(doc[i])
					}
					if dot >= cutoff {
						m.cosine = max(-1, min(1, dot))
						semantic = true
					}
				}
			}
			lexical := c.overlap > 0 && knowledge.Review == nil
			for _, w := range adviceTerms(v.Statement) {
				if termSet[w] {
					lexical = true
					break
				}
			}
			if !lexical && !semantic {
				if c.scope == "global" || knowledge.SupportStatus != "current" || len(terms) == 0 {
					continue
				}
				found, partial, err := s.adviceGraphMatch(c, termSet)
				if err != nil {
					return protocol.TaskAdviceResult{}, err
				}
				if !found {
					limited = limited || partial
					continue
				}
				m.graph = 0.15
			}
			partial, err := s.gateAdvice(r, knowledge, &m.item, conflictLimit)
			if err != nil {
				return protocol.TaskAdviceResult{}, err
			}
			limited = limited || partial
			if v.Procedure != nil && m.item.Disposition != "withheld" {
				gateProcedure(v.Procedure, bindings, &m.item)
			}
			if m.item.Disposition == "recommended" {
				recommendations++
			}
			matches = append(matches, m)
		}
		inspected += min(take, len(page))
		if len(page) <= take {
			break
		}
		if recommendations >= r.MaxItems {
			// A large first item might not actually fit. Keep refilling for a
			// complete recommendation instead of counting inaccessible bytes.
			tmp, err := s.packRankedAdvice(r, rankAdvice(matches, r.Goal), reasons, transfers)
			if err != nil {
				return protocol.TaskAdviceResult{}, err
			}
			count := 0
			for _, item := range tmp.Items {
				if item.Disposition == "recommended" {
					count++
				}
			}
			if count >= r.MaxItems {
				break
			}
		}
		if inspected == inspectionLimit {
			limited = true
		}
	}
	if limited {
		reasons = append(reasons, "CANDIDATE_BUDGET_EXHAUSTED")
	} else if recommendations == 0 {
		reasons = append(reasons, "NO_APPLICABLE_KNOWLEDGE")
	}
	return s.packRankedAdvice(r, rankAdvice(matches, r.Goal), reasons, transfers)
}

// Only inspect target outcomes for public items that could fit in the packet.
// Adding a summary may displace an item, in which case the next fitting
// revision also needs its summary before delivery. One head per family is
// visible during this request.
func (s *Store) packRankedAdvice(r protocol.TaskAdviceRequest, items []protocol.AdviceItem, reasons []string, transfers map[string]*protocol.TransferResults) (protocol.TaskAdviceResult, error) {
	if transfers == nil {
		return protocol.BuildTaskAdvice(r, items, reasons)
	}
	for {
		for i := range items {
			if items[i].Scope == "global" {
				items[i].TransferResults = transfers[items[i].KnowledgeID]
			}
		}
		packet, err := protocol.BuildTaskAdvice(r, items, reasons)
		if err != nil {
			return packet, err
		}
		enriched := false
		for _, item := range packet.Items {
			if item.Scope != "global" || item.TransferResults != nil || slices.Contains(item.Reasons, "LEGACY_UNQUALIFIED") {
				continue
			}
			summary, err := s.transferResults(r.Scope, item.KnowledgeID, item.Revision)
			if err != nil {
				return protocol.TaskAdviceResult{}, err
			}
			transfers[item.KnowledgeID] = summary
			enriched = true
		}
		if !enriched {
			return packet, nil
		}
	}
}

func (s *Store) gateAdvice(r protocol.TaskAdviceRequest, k protocol.KnowledgeReadResult, item *protocol.AdviceItem, limit int) (bool, error) {
	v := k.Revision
	item.Disposition = "withheld"
	if k.Review == nil {
		item.Reasons = []string{"LEGACY_UNQUALIFIED"}
		return false, nil
	}
	if v.Scope != "global" && k.SupportStatus != "current" {
		item.Reasons = []string{"EVIDENCE_STALE"}
		return false, nil
	}
	condition, err := protocol.EvaluateConditions(v.AppliesWhen, v.ExcludedWhen, r.Context)
	if err != nil {
		item.Reasons = []string{"LEGACY_UNQUALIFIED"}
		return false, nil
	}
	if condition.State == protocol.ConditionMismatch {
		item.Reasons = []string{"CONTEXT_MISMATCH"}
		return false, nil
	}
	pairs, partial, err := s.reviewConflicts(v, r, limit, forTaskAdvice)
	if err != nil {
		return false, err
	}
	if partial || len(pairs) > 0 {
		item.Conflicts = pairs
		for _, pair := range pairs {
			item.ConflictIDs = append(item.ConflictIDs, pair.ReviewID)
		}
		item.Reasons = []string{"CONFLICT_UNRESOLVED"}
		if partial {
			item.Reasons = append(item.Reasons, "CANDIDATE_BUDGET_EXHAUSTED")
		}
		return partial, nil
	}
	if condition.State == protocol.ConditionUnknown {
		item.Disposition = "conditional"
		item.MissingFields = condition.Missing
		item.Reasons = []string{"CONTEXT_MISSING"}
		return false, nil
	}
	item.Disposition = "recommended"
	item.Reasons = []string{}
	return false, nil
}

func rankAdvice(matches []adviceMatch, goal string) []protocol.AdviceItem {
	// A withheld prefix must affect neither a recommendation's BM25 document
	// frequency nor its final slot. The existing hybrid score weights and
	// stable identity ties apply only among items of the same disposition.
	var out []protocol.AdviceItem
	for _, disposition := range []string{"recommended", "conditional", "withheld"} {
		var group []adviceMatch
		var docs []protocol.Memory
		for _, m := range matches {
			if m.item.Disposition == disposition {
				group = append(group, m)
				docs = append(docs, protocol.Memory{ID: m.item.KnowledgeID, Text: m.item.Statement})
			}
		}
		lexical := map[string]float64{}
		for _, m := range (collection{buildIndex(docs)}).textMatches(goal) {
			lexical[m.ID] = m.Reason.BM25 / (1 + m.Reason.BM25)
		}
		for i, m := range group {
			group[i].score = lexical[m.item.KnowledgeID] + 0.65*m.cosine + m.graph
		}
		slices.SortFunc(group, func(a, b adviceMatch) int {
			if s := cmp.Compare(b.score, a.score); s != 0 {
				return s
			}
			if s := cmp.Compare(a.item.KnowledgeID, b.item.KnowledgeID); s != 0 {
				return s
			}
			return cmp.Compare(a.item.Revision, b.item.Revision)
		})
		// Reserve the second applicable slot for the other guidance kind,
		// when present, before repeating the same kind.
		if disposition == "recommended" && len(group) > 1 {
			for i := 1; i < len(group); i++ {
				if group[i].item.KnowledgeKind != group[0].item.KnowledgeKind {
					next := group[i]
					copy(group[2:i+1], group[1:i])
					group[1] = next
					break
				}
			}
		}
		for _, m := range group {
			out = append(out, m.item)
		}
	}
	return out
}

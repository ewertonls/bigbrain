package store

import (
	"strconv"

	"github.com/ewertonls/bigbrain/internal/protocol"
)

// Each entry advances the stored version by one, inside the same transaction
// as the version marker. Entry zero creates the original Foundation schema.
var migrations = [][]string{
	{
		"CREATE NODE TABLE BigBrainSchema(name STRING, version STRING, PRIMARY KEY(name));",
		"CREATE NODE TABLE Memory(id STRING, scope STRING, text STRING, source STRING, recorded_at STRING, PRIMARY KEY(id));",
		"CREATE NODE TABLE Receipt(key STRING, operation STRING, scope STRING, fingerprint STRING, result_id STRING, PRIMARY KEY(key));",
		"CREATE REL TABLE Evidence(FROM Memory TO Memory, id STRING, kind STRING, weight DOUBLE, source STRING);",
		"CREATE (:BigBrainSchema {name: 'foundation', version: '1'});",
	},
	{
		"ALTER TABLE Memory ADD memory_type STRING DEFAULT 'unknown';",
	},
	{
		"ALTER TABLE Evidence ADD scope STRING;",
		"MATCH (a:Memory)-[e:Evidence]->(:Memory) SET e.scope = a.scope;",
	},
	{
		"ALTER TABLE Memory ADD status STRING DEFAULT 'active';",
		"ALTER TABLE Memory ADD invalid_reason STRING;",
		"ALTER TABLE Memory ADD invalid_source STRING;",
		"ALTER TABLE Memory ADD invalid_at STRING;",
		"ALTER TABLE Receipt ADD deleted BOOL DEFAULT false;",
	},
	{
		// LadybugDB exports omit column defaults. Writes made after importing
		// a v4 database could leave new memories and receipts without a status.
		"MATCH (m:Memory) WHERE m.status IS NULL SET m.status = 'active';",
		"MATCH (r:Receipt) WHERE r.deleted IS NULL SET r.deleted = false;",
	},
	{
		// Older links have no recorded values for these attributes.
		"ALTER TABLE Evidence ADD confidence DOUBLE;",
		"ALTER TABLE Evidence ADD activation_count INT64;",
		"ALTER TABLE Evidence ADD last_activated_at STRING;",
		"ALTER TABLE Evidence ADD created_at STRING;",
	},
	{
		"ALTER TABLE Memory ADD proposal_origin STRING;",
		"ALTER TABLE Memory ADD proposal_producer STRING;",
		"ALTER TABLE Memory ADD proposal_applies_when STRING;",
		"ALTER TABLE Memory ADD proposal_rationale STRING;",
	},
	{
		"CREATE NODE TABLE EdgeAdjustment(id STRING, scope STRING, relationship_id STRING, weight DOUBLE, confidence DOUBLE, activation_count INT64, last_activated_at STRING, PRIMARY KEY(id));",
		"CREATE NODE TABLE FeedbackEvent(id STRING, scope STRING, relationship_id STRING, action STRING, author STRING, source STRING, evidence_id STRING, recorded_at STRING, weight DOUBLE, confidence DOUBLE, activation_count INT64, last_activated_at STRING, cutoff STRING, PRIMARY KEY(id));",
		"ALTER TABLE Memory ADD review_outcome STRING;",
		"ALTER TABLE Memory ADD review_superseding_side STRING;",
		"ALTER TABLE Memory ADD review_applies_when STRING;",
		"ALTER TABLE Memory ADD review_rationale STRING;",
		"ALTER TABLE Memory ADD review_author STRING;",
	},
	{
		// Historical records have no observed evidence origin, group or check.
		"ALTER TABLE Memory ADD evidence_origin STRING;",
		"ALTER TABLE Memory ADD evidence_group_id STRING;",
		"ALTER TABLE Memory ADD observed_at STRING;",
		"ALTER TABLE Memory ADD check_receipt STRING;",
		// Store bounded canonical descriptive fields in payload. Keep ownership,
		// attribution and material references queryable without parsing JSON.
		"CREATE NODE TABLE LearningExperience(id STRING, scope STRING, task_id STRING, host_session_id STRING, evidence_ids STRING[], payload STRING, recorded_at STRING, PRIMARY KEY(id));",
		"CREATE NODE TABLE LearningAttempt(id STRING, scope STRING, experience_id STRING, previous_attempt_id STRING, evidence_ids STRING[], payload STRING, recorded_at STRING, PRIMARY KEY(id));",
		"CREATE NODE TABLE LearningOutcome(id STRING, scope STRING, target_kind STRING, target_id STRING, execution_id STRING, supersedes_assessment_id STRING, result STRING, verification_kind STRING, verification_evidence_ids STRING[], utility STRING, utility_evidence_ids STRING[], payload STRING, recorded_at STRING, PRIMARY KEY(id));",
		// The application key includes the project scope of the adapter's ID.
		"CREATE NODE TABLE LearningApplication(id STRING, scope STRING, application_id STRING, experience_id STRING, attempt_id STRING, knowledge_id STRING, knowledge_revision INT64, current_event_id STRING, PRIMARY KEY(id));",
		"CREATE NODE TABLE LearningApplicationEvent(id STRING, scope STRING, application_id STRING, previous_event_id STRING, state STRING, payload STRING, recorded_at STRING, PRIMARY KEY(id));",
		"CREATE NODE TABLE LearningHead(knowledge_id STRING, scope STRING, revision INT64, PRIMARY KEY(knowledge_id));",
		"CREATE NODE TABLE LearningRevision(id STRING, knowledge_id STRING, scope STRING, revision INT64, lifecycle STRING, required_support INT64, payload STRING, PRIMARY KEY(id));",
		"CREATE REL TABLE LearningSupport(FROM LearningRevision TO Memory, scope STRING);",
	},
	{
		// Only structured submissions populate these fields. Their scoped
		// graph edges own the source IDs, so deletion can detach citations.
		"ALTER TABLE Memory ADD candidate_payload STRING;",
		"ALTER TABLE Memory ADD candidate_experience_id STRING;",
		"ALTER TABLE Memory ADD candidate_support_count INT64;",
		"ALTER TABLE Memory ADD candidate_contrary_count INT64;",
	},
	{
		"ALTER TABLE Memory ADD candidate_review_id STRING;",
		"CREATE NODE TABLE LearningReview(id STRING, scope STRING, proposal_id STRING, previous_id STRING, decision STRING, payload STRING, recorded_at STRING, PRIMARY KEY(id));",
	},
	{
		// An older writer cannot safely delete an episode owning applications.
		// Keep the cardinality of the proof after erased source IDs are detached.
		"ALTER TABLE LearningOutcome ADD original_utility_evidence_count INT64;",
	},
	{
		"ALTER TABLE LearningRevision ADD search_terms STRING[];",
	},
	{
		// The origin owns the derivation. Public reads use the approved
		// revision itself, even after the originating revision is erased.
		"CREATE REL TABLE LearningPublication(FROM LearningRevision TO LearningRevision, scope STRING);",
	},
	{
		"CREATE REL TABLE LearningClaim(FROM Memory TO LearningRevision, scope STRING, side STRING);",
	},
	{
		"ALTER TABLE LearningRevision ADD material_stale BOOL;",
		"ALTER TABLE LearningOutcome ADD original_verification_evidence_count INT64;",
		"ALTER TABLE LearningRevision ADD required_contrary INT64;",
		"ALTER TABLE LearningRevision ADD required_assessments INT64;",
		"CREATE REL TABLE LearningCounterevidence(FROM LearningRevision TO Memory, scope STRING);",
		"CREATE REL TABLE LearningAssessmentSupport(FROM LearningRevision TO LearningOutcome, scope STRING, verification_count INT64, utility_count INT64);",
		"CREATE NODE TABLE LearningPublicationNotice(id STRING, publication_id STRING, scope STRING, publication_kind STRING, PRIMARY KEY(id));",
	},
	{
		// Earlier writers could only cite a revision in the owning project.
		"ALTER TABLE LearningApplication ADD knowledge_scope STRING;",
	},
	{
		// These declarations are separate from generic preference memories.
		"CREATE NODE TABLE PreferenceHead(binding STRING, preference_id STRING, scope STRING, user_id STRING, topic STRING, revision INT64, PRIMARY KEY(binding));",
		"CREATE NODE TABLE PreferenceRevision(id STRING, preference_id STRING, scope STRING, user_id STRING, topic STRING, revision INT64, payload STRING, PRIMARY KEY(id));",
	},
	{
		// Only a new, reviewed procedure may opt into parameterized advice.
		"ALTER TABLE LearningRevision ADD is_procedure BOOL DEFAULT false;",
		"ALTER TABLE LearningReview ADD procedure_digest STRING;",
	},
	{
		// A public procedure and its approval survive removal of the private
		// project. This table contains only the portable review attribution.
		"CREATE NODE TABLE LearningPublicApproval(id STRING, payload STRING, digest STRING, PRIMARY KEY(id));",
	},
}

func (s *Store) openSchema() error {
	tables, err := s.query("CALL SHOW_TABLES() RETURN name;", nil)
	if err != nil {
		return protocol.NewError("DATABASE_UNAVAILABLE", "Could not read the LadybugDB catalog: "+err.Error())
	}
	version := 0
	if len(tables) != 0 {
		rows, err := s.query("MATCH (s:BigBrainSchema {name: 'foundation'}) RETURN s.version;", nil)
		if err != nil || len(rows) != 1 {
			return protocol.NewError("DATABASE_INCOMPATIBLE", "Missing BigBrain schema version.")
		}
		value, _ := rows[0][0].(string)
		version, err = strconv.Atoi(value)
		if err != nil || version < 1 || version > len(migrations) {
			return protocol.NewError("DATABASE_INCOMPATIBLE", "Unsupported BigBrain schema version.")
		}
	}
	if version == len(migrations) {
		return s.checkSchema()
	}
	if _, err := s.query("BEGIN TRANSACTION;", nil); err != nil {
		return err
	}
	committed := false
	defer s.rollbackUnlessCommitted(&committed)
	for index, migration := range migrations[version:] {
		for _, statement := range migration {
			if _, err := s.query(statement, nil); err != nil {
				return protocol.NewError("DATABASE_INCOMPATIBLE", "Could not apply the BigBrain schema migration: "+err.Error())
			}
		}
		if version+index+1 == 13 {
			if err := s.backfillAdviceTerms(); err != nil {
				return protocol.NewError("DATABASE_INCOMPATIBLE", "Could not index the stored knowledge revisions: "+err.Error())
			}
		}
		if version+index+1 == 16 {
			if err := s.backfillMaterialDependencies(); err != nil {
				return protocol.NewError("DATABASE_INCOMPATIBLE", "Could not recover local revision dependencies: "+err.Error())
			}
			if err := s.backfillPublicationNotices(); err != nil {
				return protocol.NewError("DATABASE_INCOMPATIBLE", "Could not recover publication review notices: "+err.Error())
			}
		}
	}
	if err := s.checkSchema(); err != nil {
		return err
	}
	if _, err := s.query("MATCH (s:BigBrainSchema {name: 'foundation'}) SET s.version = $version;",
		map[string]any{"version": strconv.Itoa(len(migrations))}); err != nil {
		return err
	}
	_, err = s.query("COMMIT;", nil)
	committed = err == nil
	return err
}

func (s *Store) checkSchema() error {
	for _, statement := range []string{
		"MATCH (m:Memory) RETURN m.id, m.scope, m.text, m.source, m.recorded_at, m.memory_type, m.status, m.invalid_reason, m.invalid_source, m.invalid_at LIMIT 0;",
		"MATCH (m:Memory) RETURN m.proposal_origin, m.proposal_producer, m.proposal_applies_when, m.proposal_rationale LIMIT 0;",
		"MATCH (m:Memory) RETURN m.candidate_payload, m.candidate_experience_id, m.candidate_support_count, m.candidate_contrary_count LIMIT 0;",
		"MATCH (m:Memory) RETURN m.candidate_review_id LIMIT 0;",
		"MATCH (r:LearningReview) RETURN r.id,r.scope,r.proposal_id,r.previous_id,r.decision,r.payload,r.recorded_at LIMIT 0;",
		"MATCH (m:Memory) RETURN m.review_outcome, m.review_superseding_side, m.review_applies_when, m.review_rationale, m.review_author LIMIT 0;",
		"MATCH (a:EdgeAdjustment) RETURN a.id, a.scope, a.relationship_id, a.weight, a.confidence, a.activation_count, a.last_activated_at LIMIT 0;",
		"MATCH (f:FeedbackEvent) RETURN f.id, f.scope, f.relationship_id, f.action, f.author, f.source, f.evidence_id, f.recorded_at, f.weight, f.confidence, f.activation_count, f.last_activated_at, f.cutoff LIMIT 0;",
		"MATCH (r:Receipt) RETURN r.key, r.operation, r.scope, r.fingerprint, r.result_id, r.deleted LIMIT 0;",
		"MATCH (:Memory)-[r:Evidence]->(:Memory) RETURN r.id, r.kind, r.weight, r.source, r.scope, r.confidence, r.activation_count, r.last_activated_at, r.created_at LIMIT 0;",
		"MATCH (m:Memory) RETURN m.evidence_origin, m.evidence_group_id, m.observed_at, m.check_receipt LIMIT 0;",
		"MATCH (e:LearningExperience) RETURN e.id, e.scope, e.task_id, e.host_session_id, e.evidence_ids, e.payload, e.recorded_at LIMIT 0;",
		"MATCH (a:LearningAttempt) RETURN a.id, a.scope, a.experience_id, a.previous_attempt_id, a.evidence_ids, a.payload, a.recorded_at LIMIT 0;",
		"MATCH (o:LearningOutcome) RETURN o.id, o.scope, o.target_kind, o.target_id, o.execution_id, o.supersedes_assessment_id, o.result, o.verification_kind, o.verification_evidence_ids, o.utility, o.utility_evidence_ids, o.payload, o.recorded_at LIMIT 0;",
		"MATCH (o:LearningOutcome) RETURN o.original_utility_evidence_count LIMIT 0;",
		"MATCH (v:LearningRevision) RETURN v.search_terms,v.is_procedure LIMIT 0;",
		"MATCH (r:LearningReview) RETURN r.procedure_digest LIMIT 0;",
		"MATCH (a:LearningPublicApproval) RETURN a.id,a.payload,a.digest LIMIT 0;",
		"MATCH (a:LearningApplication) RETURN a.id, a.scope, a.application_id, a.experience_id, a.attempt_id, a.knowledge_id, a.knowledge_revision, a.current_event_id, a.knowledge_scope LIMIT 0;",
		"MATCH (h:PreferenceHead) RETURN h.binding,h.preference_id,h.scope,h.user_id,h.topic,h.revision LIMIT 0;",
		"MATCH (v:PreferenceRevision) RETURN v.id,v.preference_id,v.scope,v.user_id,v.topic,v.revision,v.payload LIMIT 0;",
		"MATCH (e:LearningApplicationEvent) RETURN e.id, e.scope, e.application_id, e.previous_event_id, e.state, e.payload, e.recorded_at LIMIT 0;",
		"MATCH (h:LearningHead) RETURN h.knowledge_id, h.scope, h.revision LIMIT 0;",
		"MATCH (r:LearningRevision) RETURN r.id, r.knowledge_id, r.scope, r.revision, r.lifecycle, r.required_support, r.payload LIMIT 0;",
		"MATCH (:LearningRevision)-[s:LearningSupport]->(:Memory) RETURN s.scope LIMIT 0;",
		"MATCH (:LearningRevision)-[p:LearningPublication]->(:LearningRevision) RETURN p.scope LIMIT 0;",
		"MATCH (:Memory)-[c:LearningClaim]->(:LearningRevision) RETURN c.scope,c.side LIMIT 0;",
		"MATCH (v:LearningRevision) RETURN v.material_stale,v.required_contrary,v.required_assessments LIMIT 0;",
		"MATCH (o:LearningOutcome) RETURN o.original_verification_evidence_count LIMIT 0;",
		"MATCH (:LearningRevision)-[c:LearningCounterevidence]->(:Memory) RETURN c.scope LIMIT 0;",
		"MATCH (:LearningRevision)-[s:LearningAssessmentSupport]->(:LearningOutcome) RETURN s.scope,s.verification_count,s.utility_count LIMIT 0;",
		"MATCH (n:LearningPublicationNotice) RETURN n.id,n.publication_id,n.scope,n.publication_kind LIMIT 0;",
	} {
		if _, err := s.query(statement, nil); err != nil {
			return protocol.NewError("DATABASE_INCOMPATIBLE", "The database is missing part of the BigBrain schema: "+err.Error())
		}
	}
	return nil
}

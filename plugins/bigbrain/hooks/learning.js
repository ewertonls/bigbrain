import { knowledgeReviews, knowledgeReviewView } from './knowledge-review.js'

// The daemon evaluates
// saved facts itself so preparing a briefing preserves the original types.
export function learningActions(p, api) {
  const read = (op, args) => api(op, { scope: p.binding.scope, ...args })
  return {
    ...knowledgeReviews(p, read),
    async list(cursor = '') {
      const page = await read('experiences', cursor ? { limit: 10, cursor } : { limit: 10 })
      if (p.learningWritable && !p.databaseID) {
        const status = await api('status')
        if (status.binding.scope !== p.binding.scope || status.binding.session_id !== p.session ||
            !status.learning_review_writable || !status.daemon?.database_id) {
          throw new Error('Reopen Explorer with the pinned review project and session.')
        }
        p.databaseID = status.daemon.database_id
      }
      p.experiences = page.experiences
      p.experienceNext = page.next_cursor
      p.page = 'learning'
    },
    async inspect(id) {
      p.episode = await read('experience', { id })
      p.inspection = null
      p.packet = null
      p.page = 'episode'
    },
    async preview() {
      p.packet = null
      p.packet = await read('briefing', { experience_id: p.episode.experience.id,
        include_global: p.scope === 'combined', max_content_bytes: 8192, max_items: 5 })
    },
    async revision(id, ordinal, scope) {
      if (!Number.isSafeInteger(ordinal)) throw new Error('Open the candidate review or select the exact ordinal with the CLI.')
      p.inspection = null
      p.inspection = { revision: await read('revision', { knowledge_id: id, revision: ordinal,
        include_global: scope === 'global', knowledge_scope: scope || p.binding.scope }) }
    },
    async application(id) {
      p.inspection = null
      const application = await read('application', { application_id: id, event_id: '' })
      const episode = await read('experience', { id: p.episode.experience.id })
      p.episode = episode
      p.inspection = { application }
    },
    async evidence(id) {
      p.inspection = null
      p.inspection = { evidence: await read('evidence', { id }) }
    },
  }
}

export function learningView(p, ui) {
  const { heading, txt, muted, button, fact } = ui
  if (p.page === 'knowledge-review') return knowledgeReviewView(p, ui)
  const a = p.actions.learn
  const out = []
  if (p.page === 'learning') {
    out.push(heading('Experiences'))
    for (const e of p.experiences) {
      out.push(button('experience-' + e.id, e.goal, () => a.inspect(e.id)), muted(e.task_id + ' · ' + e.started_at))
    }
    if (!p.experiences.length) out.push(muted('No experiences recorded in this project.'))
    if (p.experienceNext) out.push(button('next-experiences', 'Next experiences', () => a.list(p.experienceNext)))
    return out
  }
  const { experience, attempts, assessments, applications, candidates, evidence_ids } = p.episode
  const revisionButton = (key, id, ordinal, scope) => {
    const label = id + ' · revision ' + ordinal
    if (scope === 'global' && p.scope !== 'combined') return muted(label + ' · Select Project + global to inspect')
    return button('revision-' + key, label, () => a.revision(id, ordinal, scope))
  }
  out.push(button('back-experiences', '‹ Experiences', () => a.list()), heading(experience.goal),
    muted(experience.task_id + ' · ' + experience.started_at),
    fact('Producer', experience.producer.agent + (experience.producer.model ? ' · ' + experience.producer.model : '')),
    fact('Context', JSON.stringify(experience.context)), button('briefing', 'Preview briefing', a.preview))
  if (p.packet) {
    const b = p.packet
    out.push(heading('Briefing preview'), txt(b.content), muted(b.coverage_state + ' · ' + b.content_bytes +
      ' / 8192 UTF-8 bytes · ' + b.omitted_items + ' omitted'), fact('Context fingerprint', b.context_fingerprint))
    if (b.reasons.length) out.push(muted(b.reasons.join(' · ')))
    if (b.reasons.includes('RETRIEVAL_FALLBACK')) out.push(muted('Text retrieval used because a query embedding was unavailable.'))
    for (const item of b.items) {
      out.push(txt(item.disposition + ' · ' + item.reasons.join(' · ')),
        revisionButton('brief-' + item.knowledge_id, item.knowledge_id, item.revision, item.scope))
      if (item.next_check) out.push(txt(item.next_check))
    }
  }
  out.push(heading('Attempts and observations'))
  for (const t of attempts) out.push(txt(t.approach), muted(t.id + (t.previous_attempt_id ? ' · follows ' + t.previous_attempt_id : '')))
  if (!assessments.some((r) => r.target_kind === 'experience' && r.effective)) out.push(fact('Task result', 'Unknown'))
  for (const r of assessments) {
    out.push(txt(r.target_kind + ' ' + r.target_id + ' · ' + r.result),
      muted((r.effective ? 'Effective' : 'Superseded') + ' · ' + (r.independently_verified ? 'Independently verified' : 'Unverified')),
      fact('Verification', [r.verification.assessor, r.verification.check_description, r.observed_at].join(' · ')))
    if (r.target_kind === 'application') out.push(fact('Assessed utility', r.effective_utility || 'unknown'))
  }
  out.push(heading('Recorded applications'))
  if (!applications.length) out.push(muted('No application events recorded.'))
  for (const e of applications) {
    out.push(button('application-' + e.id, e.state + ' · ' + e.application_id, () => a.application(e.application_id)))
  }
  out.push(heading('Learning and evidence'))
  for (const c of candidates) {
    out.push(txt(c.status + ' · ' + c.statement), button('review-candidate-' + c.id, 'Review candidate', () => a.candidate(c.id)))
    if (c.knowledge_id && c.revision) out.push(revisionButton(c.id, c.knowledge_id, c.revision))
  }
  if (p.episode.truncated || p.episode.candidates_truncated) out.push(muted('Additional records omitted at the inspection limit.'))
  for (const id of evidence_ids) out.push(button('evidence-' + id, 'Inspect evidence ' + id, () => a.evidence(id)))
  if (p.inspection?.revision) {
    const { revision: r, support_status } = p.inspection.revision
    out.push(heading('Reviewed revision ' + r.revision), txt(r.statement), fact('Knowledge ID', r.knowledge_id),
      fact('Lifecycle', r.lifecycle), fact('Support', support_status), fact('Approved source', r.approved_source),
      fact('Applies when', JSON.stringify(r.applies_when)), fact('Exceptions', JSON.stringify(r.excluded_when)))
  }
  if (p.learningWritable && p.inspection?.revision?.revision.scope === p.binding.scope) {
    const revision = p.inspection.revision.revision
    out.push(button('public-projection', 'Prepare public projection', () => a.transfer(revision)))
  }
  if (p.inspection?.application) {
    out.push(heading('Application receipt'))
    const events = p.inspection.application.events
    for (const e of events) {
      out.push(txt(e.state + ' · ' + e.recorded_at), txt(e.transition_reason), fact('Context fingerprint', e.context_fingerprint),
        revisionButton(e.id, e.knowledge_id, e.knowledge_revision, e.knowledge_scope))
    }
    const outcomes = assessments.filter(r => r.target_kind === 'application' && r.target_id === events[0]?.application_id && r.effective)
    for (const r of outcomes) out.push(fact('Application result', r.result), fact('Effective utility', r.effective_utility || 'unknown'))
    if (!outcomes.length) out.push(muted(p.episode.truncated ? 'Further assessments may exist beyond the read limit.' :
      'No current application assessment. Result and utility are unknown.'))
  }
  if (p.inspection?.evidence) {
    const e = p.inspection.evidence
    out.push(heading('Evidence'), txt(e.text), fact('Recorded source', e.source), fact('Evidence status', e.status))
    if (e.check_receipt) out.push(fact('Execution', e.check_receipt.execution_id),
      fact('Recorded check', e.check_receipt.check_description), fact('Artifact', e.check_receipt.artifact_ref),
      fact('Workspace file', e.artifact_status))
    if (e.invalidation) out.push(txt(e.invalidation.reason), muted(e.invalidation.source))
  }
  return out
}

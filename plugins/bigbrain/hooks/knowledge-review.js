// The native daemon interprets each saved request. Keep the original JSON
// through preview and retry, including integers that exceed JavaScript precision.
function ordinalMember(ordinal) {
  if (!/^[1-9][0-9]*$/.test(ordinal)) throw new Error('Choose an exact positive revision.')
  return ',"expected_revision":' + ordinal
}

function withMembers(fields, members) {
  return JSON.stringify(fields).slice(0, -1) + members + '}'
}

function ensureFields(text) {
  const value = JSON.parse(text)
  if (!value || Array.isArray(value) || typeof value !== 'object') {
    throw new Error('Enter the reviewed public fields as one JSON object.')
  }
  return text
}

function displayValue(value) {
  return JSON.stringify(
    value,
    (_, item) => Number.isInteger(item) && !Number.isSafeInteger(item) ? '[see exact record]' : item,
  )
}

const reviewRefusals = new Set([
  'INVALID_REQUEST',
  'INVALID_SCOPE',
  'NOT_FOUND',
  'STALE_REVISION',
  'STALE_SNAPSHOT',
  'REVIEW_REQUIRED',
  'UNSUPPORTED_CAPABILITY',
  'IDEMPOTENCY_CONFLICT',
  'RESOURCE_DELETED',
  'DATABASE_MISMATCH',
])

export function knowledgeReviews(p, read) {
  const queue = p.knowledgeQueue = []
  const forms = new Map()
  function nextKey() {
    return 'explorer/' + Date.now().toString(36) + '/' + Math.random().toString(36).slice(2)
  }
  function add(operation, request, label, key, slot) {
    if (queue.some((row) => row.slot === slot)) {
      throw new Error('Resolve or remove the existing selection before queuing another decision for this item.')
    }
    if (queue.length >= 16) throw new Error('Submit or remove existing items before adding another review.')
    queue.push({
      item: { id: key, operation, request_json: request, ...(operation === 'publish' ? { approve: true } : {}) },
      label,
      slot,
    })
  }
  return {
    async candidate(id) {
      const detail = await read('review_candidate', { proposal_id: id })
      p.reviewDetail = detail
      if (!forms.has(id)) forms.set(id, { reviewer: '', policy: '', rationale: '' })
      p.reviewForm = forms.get(id)
      p.transferForm = null
      p.page = 'knowledge-review'
    },
    transfer(revision, ordinal = String(revision.revision)) {
      ordinalMember(ordinal)
      if (revision.scope !== p.binding.scope) throw new Error('Select a revision owned by this project.')
      p.reviewDetail = null
      p.transferForm = { id: revision.knowledge_id, ordinal, fields: '', preview: null, generation: 0 }
      p.page = 'knowledge-review'
    },
    async previewPublic() {
      const f = p.transferForm
      const generation = ++f.generation
      f.preview = null
      const request = withMembers(
        { scope: p.binding.scope, knowledge_id: f.id },
        ordinalMember(f.ordinal) + ',"public_fields":' + ensureFields(f.fields),
      )
      const preview = await read('publication_preview', { request_json: request })
      if (p.transferForm === f && generation === f.generation) f.preview = preview
    },
    editProjection() {
      const f = p.transferForm
      f.generation++
      f.preview = null
      const index = queue.findIndex((row) =>
        row.slot === 'publish/' + f.id + '/' + f.ordinal && !row.awaitingReceipt && !row.result
      )
      if (index >= 0) queue.splice(index, 1)
    },
    queuePublication() {
      const f = p.transferForm, preview = f.preview
      if (!preview || preview.knowledge_id !== f.id || preview.expected_revision_text !== f.ordinal) {
        throw new Error('Preview the exact public fields first.')
      }
      const key = nextKey()
      const request = withMembers({
        key,
        scope: p.binding.scope,
        knowledge_id: f.id,
        source_snapshot: preview.source_snapshot,
      }, ordinalMember(f.ordinal) + ',"public_fields":' + ensureFields(preview.public_fields_json))
      add('publish', request, 'Publish ' + f.id + ' · revision ' + f.ordinal, key, 'publish/' + f.id + '/' + f.ordinal)
      f.preview = null
    },
    queueDecision(decision) {
      const d = p.reviewDetail, c = d.candidate, f = p.reviewForm
      if (!f.reviewer.trim() || !f.policy.trim()) throw new Error('Enter the reviewer and policy version.')
      if (decision !== 'revise' && !f.rationale.trim()) {
        throw new Error('Enter the rationale for this candidate decision.')
      }
      const key = nextKey(),
        review = { reviewer: f.reviewer, policy_version: f.policy, reviewed_at: new Date().toISOString() }
      const common = { scope: p.binding.scope, key, source_snapshot: c.source_snapshot, proposal_id: c.id }
      if (decision === 'revise') {
        add(
          'revise',
          withMembers(
            { ...common, knowledge_id: c.base.knowledge_id, revert_revision: null, review },
            ordinalMember(d.expected_revision_text),
          ),
          'Revise ' + c.base.knowledge_id + ' · ' + d.expected_revision_text,
          key,
          c.id,
        )
      } else {
        add(
          'qualify',
          JSON.stringify({
            ...common,
            expected_review_id: d.expected_review_id,
            decision,
            rationale: f.rationale,
            ...review,
          }),
          decision + ' · ' + c.id,
          key,
          c.id,
        )
      }
    },
    async submitQueue(selected) {
      if (!p.learningWritable || !p.databaseID) throw new Error('Reopen this session with /bigbrain-explorer review.')
      const rows = selected ? [selected] : queue.filter((row) => !row.result)
      if (!rows.length) return
      for (const row of rows) row.awaitingReceipt = true
      const answer = await read('review_batch', {
        session_id: p.session,
        database_id: p.databaseID,
        items: rows.map((row) => row.item),
      })
      for (const row of rows) {
        const matches = answer.items.filter((r) => r.id === row.item.id)
        const result = matches.length === 1 ? matches[0] : null
        row.result = result?.result?.id && !result.error ? result.result : null
        row.error = row.result
          ? null
          : result?.error || { code: 'INVALID_RESPONSE', message: 'Retry the saved request.' }
        row.awaitingReceipt = !row.result && !reviewRefusals.has(row.error.code)
      }
    },
  }
}

export function knowledgeReviewView(p, { heading, txt, muted, button, fact, Input, refresh }) {
  const a = p.actions.learn
  const out = [button('back-episode', '‹ Experience', () => {
    p.page = 'episode'
  })]
  const input = (key, label, object, field, onEdit) => {
    const change = (value) => {
      if (object[field] !== value) {
        object[field] = value
        if (onEdit) onEdit()
      }
    }
    return Input({ key, label, value: object[field], onInput: change, onSubmit: change })
  }
  if (p.reviewDetail) {
    const d = p.reviewDetail, c = d.candidate
    out.push(
      heading('Candidate review'),
      txt(c.statement),
      fact('Candidate', c.id),
      fact('Status', c.lifecycle),
      fact('Proposed applicability', displayValue(c.applies_when)),
      fact('Proposed exceptions', displayValue(c.excluded_when)),
      fact('Verification', (c.verification_recipe || []).join('\n')),
      fact('Producer rationale', c.rationale),
      fact('Expected review', d.expected_review_id || 'First decision'),
    )
    function showEvidence(side, record, label) {
      const ids = record[side + '_evidence_ids'] || []
      const required = record[side === 'supporting' ? 'required_support_count' : 'required_contrary_count']
      const states = ids.map((id) => id + ' · ' + (d.evidence_status?.[id] || 'uninspected'))
      if (required > ids.length) states.push((required - ids.length) + ' original reference(s) unavailable')
      out.push(fact(label + ' ' + side + ' evidence', states.join('\n') || 'None recorded'))
    }
    for (const side of ['supporting', 'contrary']) {
      if (d.base_evidence) showEvidence(side, d.base_evidence, 'Previous')
      showEvidence(side, c, 'Proposed')
    }
    if (c.base && !d.base_evidence) out.push(muted('The original base evidence references are unavailable.'))
    if (d.base) {
      out.push(
        fact('Expected revision', d.expected_revision_text),
        fact('Previous statement', d.base.revision.statement),
        fact('Previous applicability', displayValue(d.base.revision.applies_when)),
        fact('Previous exceptions', displayValue(d.base.revision.excluded_when)),
        fact('Exact base record', d.base_json),
      )
    }
    if (d.current) {
      out.push(fact('Current revision', d.current_revision_text), fact('Exact current record', d.current_json))
    }
    out.push(fact('Exact candidate record', d.candidate_json))
    if (p.learningWritable) {
      const f = p.reviewForm
      const owned = d.current || d.base
      if (owned?.revision?.scope === p.binding.scope) {
        const ordinal = d.current ? d.current_revision_text : d.expected_revision_text
        out.push(
          button(
            'public-from-candidate',
            'Prepare public projection of revision ' + ordinal,
            () => a.transfer(owned.revision, ordinal),
          ),
        )
      }
      out.push(
        input('knowledge-reviewer', 'Reviewer', f, 'reviewer'),
        input('knowledge-policy', 'Policy version', f, 'policy'),
        input('knowledge-rationale', 'Review rationale', f, 'rationale'),
      )
      for (
        const [value, label] of [
          [c.base ? 'revise' : 'accept', c.base ? 'Apply proposed revision' : 'Accept locally'],
          ['narrow', 'Request narrower evidence'],
          ['reject', 'Reject candidate'],
          ['dispute', 'Record dispute'],
        ]
      ) {
        out.push(button('queue-' + value, 'Queue · ' + label, () => a.queueDecision(value)))
      }
    }
  } else if (p.transferForm) {
    const f = p.transferForm
    out.push(
      heading('Public projection'),
      fact('Origin revision', f.id + ' · ' + f.ordinal),
      input('public-fields', 'Public fields JSON', f, 'fields', () => {
        a.editProjection()
        refresh()
      }),
      button('preview-fields', 'Preview public fields', a.previewPublic),
    )
    if (f.preview) {
      out.push(
        fact('Exact fields for global publication', f.preview.public_fields_json),
        button('approve-publication', 'Approve these fields and queue publication', a.queuePublication),
      )
    }
  }
  if (!p.learningWritable) out.push(muted('Open /bigbrain-explorer review to record a decision.'))
  if (p.knowledgeQueue.length) {
    out.push(heading('Selected reviews'))
    for (const row of p.knowledgeQueue) {
      out.push(txt(row.label), fact('Exact queued request', row.item.request_json))
      if (row.result) out.push(fact(row.result.replayed ? 'Replayed' : 'Saved', row.result.id))
      if (row.error) out.push(fact(row.error.code, row.error.message))
      if (row.awaitingReceipt || row.error) {
        out.push(button('retry-' + row.item.id, 'Retry exact request', () => a.submitQueue(row)))
      }
      if (!row.awaitingReceipt) {
        out.push(button('remove-' + row.item.id, 'Remove from queue', () => {
          p.knowledgeQueue.splice(p.knowledgeQueue.indexOf(row), 1)
        }))
      }
    }
    if (p.knowledgeQueue.some((row) => !row.result)) {
      out.push(button('submit-reviews', 'Submit selected reviews', () => a.submitQueue()))
    }
  }
  return out
}

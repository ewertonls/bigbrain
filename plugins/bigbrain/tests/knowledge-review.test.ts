import { expect, test } from 'claude-code/testing'
import { learningActions } from '../hooks/learning.js'
import { knowledgeReviews, knowledgeReviewView } from '../hooks/knowledge-review.js'

test('editing public fields discards a delayed response for the prior public body', {}, async () => {
  let release!: (value: unknown) => void
  const pending = new Promise((resolve) => {
    release = resolve
  })
  const p: any = { binding: { scope: 'project:demo' }, learningWritable: true, actions: {} }
  const actions = p.actions.learn = knowledgeReviews(p, () => pending)
  actions.transfer({ scope: p.binding.scope, knowledge_id: 'family', revision: 1 })
  let field: any
  const ui: any = {
    heading: () => {},
    txt: () => {},
    muted: () => {},
    button: () => {},
    fact: () => {},
    refresh: () => {},
    Input: (props: any) => {
      field = props
    },
  }
  knowledgeReviewView(p, ui)
  field.onInput('{"statement":"first"}')
  const response = actions.previewPublic()
  field.onInput('{"statement":"edited"}')
  release({
    knowledge_id: 'family',
    expected_revision_text: '1',
    source_snapshot: 'x',
    public_fields_json: '{"statement":"first"}',
  })
  await response
  expect(p.transferForm.preview).toBeNull()
  expect(p.transferForm.fields).toBe('{"statement":"edited"}')
  expect(p.knowledgeQueue).toEqual([])
})

test('a writable pane pins its first running daemon after startup', {}, async () => {
  const p: any = { binding: { scope: 'project:demo' }, session: 's', learningWritable: true }
  let statusReads = 0
  const actions = learningActions(p, async (op: string) => {
    if (op === 'status') {
      statusReads++
      return {
        binding: { scope: 'project:demo', session_id: 's' },
        learning_review_writable: true,
        daemon: { database_id: 'db' },
      }
    }
    return { experiences: [] }
  })
  await actions.list()
  await actions.list()
  expect(p.databaseID).toBe('db')
  expect(statusReads).toBe(1)
})

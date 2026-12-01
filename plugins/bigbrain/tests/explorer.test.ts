import { expect, test } from 'claude-code/testing'

const pane = {
  plugin: 'bigbrain',
  component: 'Pane',
  requestId: 'bigbrain-explorer',
  surface: 'terminal',
  props: { title: 'BigBrain Explorer', isFocused: true, bodyColumns: 44 },
} as const

test(
  'keeps memories available through a handoff read failure and reviews the displayed revision after retry',
  { timeoutMs: 20000 },
  async ($, on) => {
    let session = 'first'
    let draftsUnavailable = true
    const revisions: number[] = []
    const draft = {
      id: 'd1',
      revision: 4,
      status: 'draft',
      origin: { scope: 'project:demo' },
      content: {
        producer: 'handoff',
        memory: { text: 'Use sockets', type: 'decision', source: 'design.md' },
        evidence: { text: 'Observed in tests', type: 'observation', source: 'tests.md' },
      },
    }
    const memory = { ...draft.content.memory, id: 'm1', scope: draft.origin.scope }
    on('session.id', () => ({ value: session }))
    on('session.cwd', () => ({ value: '/workspace' }))
    on('ui.open', () => ({ value: { isPlaced: true } }))
    on('process.spawn', async function* (_, e) {
      expect(e.argv.slice(1)).toEqual([
        '--claude',
        'ui',
        '--connect-only',
        '--cwd',
        '/workspace',
        '--session',
        'first',
      ])
      yield { stream: 'stdout', text: 'http://127.0.0.1:9101/' }
      yield { stream: 'stdout', text: '#private\n' }
      return { value: { code: 0, signal: null } }
    })
    on('http.fetch', (_, e) => {
      const path = new URL(e.url).pathname
      expect(e.init.headers.Authorization).toBe('Bearer private')
      let result: unknown
      let error
      if (path === '/api/status') result = { binding: { scope: 'project:demo', session_id: session }, daemon: { state: 'running' } }
      if (path === '/api/browse') result = { memories: [memory] }
      if (path === '/api/history') result = { memory, related: [], status: 'active' }
      if (path === '/api/drafts') {
        if (draftsUnavailable) error = { message: 'Cannot read handoffs.' }
        else result = [draft]
      }
      if (path === '/api/edit') {
        const edit = JSON.parse(e.init.body as string)
        expect(edit.revision).toBe(draft.revision)
        expect(edit.content.evidence).toEqual(draft.content.evidence)
        draft.content = edit.content
        draft.revision++
        result = draft
      }
      if (path === '/api/save') {
        const action = JSON.parse(e.init.body as string)
        expect(action.id).toBe('d1')
        revisions.push(action.revision)
        if (action.revision !== draft.revision) error = { message: 'Stale draft revision.' }
        else draft.status = 'saved'
      }
      return {
        value: {
          ok: !error,
          status: error ? 400 : 200,
          headers: {},
          text: JSON.stringify({ result, error }),
        },
      }
    })
    await $.command.run({ command: 'bigbrain-explorer', args: '' })
    const ui = await $.ui.mount(pane)
    expect(await ui.find({ key: 'save' })).toBeUndefined()
    expect(await ui.find({ type: 'Text', text: 'Pending handoff count unavailable.' })).toBeDefined()
    await ui.press({ key: 'm1' })
    expect(await ui.find({ type: 'Text', text: 'design.md' })).toBeDefined()
    await ui.press({ key: 'back-detail' })
    await ui.press({ key: 'drafts' })
    expect(await ui.find({ type: 'Text', text: 'Cannot read handoffs.' })).toBeDefined()
    draftsUnavailable = false
    await ui.press({ key: 'overview' })
    expect(await ui.find({ key: 'drafts', text: 'Handoff review · 1 pending' })).toBeDefined()
    expect(await ui.find({ type: 'Text', text: 'Pending handoff count unavailable.' })).toBeUndefined()
    await ui.press({ key: 'drafts' })
    await ui.press({ key: 'd1' })
    expect(await ui.find({ type: 'Text', text: 'design.md' })).toBeDefined()
    expect(revisions).toEqual([])
    draft.revision++
    draft.content.memory.text = 'Use local sockets'
    await ui.press({ key: 'save' })
    expect(await ui.find({ type: 'Text', text: 'Stale draft revision.' })).toBeDefined()
    await ui.press({ key: 'drafts' })
    await ui.press({ key: 'd1' })
    expect(await ui.find({ type: 'Text', text: 'Use local sockets' })).toBeDefined()
    await ui.press({ key: 'edit' })
    await ui.input({ key: 'memory-source', text: 'updated-design.md', kind: 'change' })
    await ui.press({ key: 'apply' })
    await ui.press({ key: 'd1' })
    expect(await ui.find({ type: 'Text', text: 'updated-design.md' })).toBeDefined()
    await ui.press({ key: 'save' })
    expect(revisions).toEqual([4, 6])
    expect(draft.status).toBe('saved')
    session = 'other'
    await ui.press({ key: 'overview' })
    expect(await ui.find({ key: 'd1' })).toBeUndefined()
  },
)

for (const surface of ['terminal', 'desktop'] as const) {
  test(surface + ' shows global settings and keeps a long installation cancelable', { timeoutMs: 30000 }, async ($, on) => {
    const config = {
      state: 'unconfigured', model: { source: 'default' }, models_directory: '/models',
      directory_source: 'global', min_cosine: null, cutoff_source: 'default', vector_enabled: true, vector_source: 'default',
    }
    let job: Record<string, unknown> = {}
    const operations: string[] = []
    on('session.id', () => ({ value: 's' }))
    on('session.cwd', () => ({ value: '/unbound' }))
    on('ui.open', () => ({ value: { isPlaced: true } }))
    on('process.run', () => { throw new Error('Unexpected daemon startup') })
    on('process.spawn', async function* () {
      yield { stream: 'stdout', text: 'http://127.0.0.1:9101/#secret\n' }
      return { value: { code: 0, signal: null } }
    })
    on('http.fetch', (_, e) => {
      const op = new URL(e.url).pathname.slice(5)
      const data = JSON.parse((e.init.body as string) || '{}')
      operations.push(op)
      if (op !== 'status') expect(data.scope).toBe('global')
      let result: unknown
      if (op === 'status') result = { binding: { scope: 'global', models_only: true, session_id: 's' }, daemon: { state: 'stopped' } }
      if (op === 'model_status') result = { scope: 'global', configured: config, daemon: { state: 'stopped' }, active: null }
      if (op === 'model_catalog') result = data.value ? [] : [{ id: 'blink-multilingual', repo: 'minishlab/blink', revision: 'rev' }]
      if (op === 'model_install') job = { id: 'j', model: data.value, directory: '/models', state: 'running', phase: 'downloading', received: 1234, total: 9999 }
      if (op === 'model_cancel') { expect(data.job).toBe('j'); job.state = 'canceled' }
      if (['model_job', 'model_install', 'model_cancel'].includes(op)) result = job
      if (op === 'model_directories') result = { path: '/models', parent: '/', children: ['shared'] }
      if (op === 'model_edit') { expect(data.action).toBe('dir'); config.models_directory = data.value; result = {} }
      return { value: { ok: true, status: 200, headers: {}, text: JSON.stringify({ result }) } }
    })
    await $.command.run({ command: 'bigbrain-explorer', args: '' })
    const ui = await $.ui.mount({ ...pane, surface })
    expect(await ui.find({ type: 'Text', text: 'Global settings' })).toBeDefined()
    expect(await ui.find({ type: 'Text', text: 'No live model status.' })).toBeDefined()
    expect(await ui.find({ key: 'model-inherit' })).toBeUndefined()
    await ui.press({ key: 'model-directory' })
    await ui.press({ key: 'model-choose' })
    await ui.press({ key: 'model-install-blink-multilingual' })
    expect(await ui.find({ type: 'Text', text: '1234 / 9999 bytes', in: 'model-transfer' })).toBeDefined()
    job.received = 2345
    await ui.advance(1000)
    expect(await ui.find({ type: 'Text', text: '2345 / 9999 bytes', in: 'model-transfer' })).toBeDefined()
    await ui.press({ key: 'model-cancel' })
    expect(await ui.find({ type: 'Text', text: 'Installation · canceled' })).toBeDefined()
    await ui.input({ key: 'model-search', text: 'no-match', kind: 'submit' })
    expect(await ui.find({ type: 'Text', text: 'No matching models.' })).toBeDefined()
    expect(operations).not.toContain('browse')
    expect(operations).not.toContain('automation')
  })
}

test(
  'desktop overview, scoped search, graph inspector and session settings',
  { timeoutMs: 45000 },
  async ($, on) => {
    const m = {
      id: 'm',
      type: 'decision',
      text: 'Use <local> transport',
      source: 'design.md',
      scope: 'project:demo',
      recorded_at: '2026-01-01T12:00:00Z',
    }
    const n = { ...m, id: 'n', text: 'Measure feedback', source: 'notes.md' }
    const invalidation = { reason: 'Metric retired', source: 'review-log.md', at: m.recorded_at }
    const path = {
      from_id: 'm',
      to_id: 'n',
      relationship_id: 'r',
      type: 'justified_by',
      source: 'link.md',
      direction: 'forward',
      weight: 1,
    }
    const automation = {
      policy: { paused: false, task_intent: false, prepare_result: false },
      policy_source: 'default',
      task_intent_state: 'disabled',
      prepare_result_state: 'disabled',
      authorized_pending: 2,
      retryable_pending: 1,
      hook_retry_limit: 1,
      task_delivery_limit_reached: false,
      hooks: { 'SessionStart/startup': m.recorded_at },
      last: null,
    }
    const requests: string[] = []
    let failGlobalStatus = true
    let failRecent = false
    on('session.id', () => ({ value: 'desktop-chat' }))
    on('session.cwd', () => ({ value: '/workspace' }))
    on('ui.open', () => ({ value: { isPlaced: true } }))
    on(
      'process.run',
      () => ({
        value: {
          stdout: '',
          stderr: '',
          exitCode: 0,
          isStdoutTruncated: false,
          isStderrTruncated: false,
        },
      }),
    )
    on('process.spawn', async function* () {
      yield { stream: 'stdout', text: 'http://127.0.0.1:9101/#secret\n' }
      return { value: { code: 0, signal: null } }
    })
    on('http.fetch', (_, e) => {
      const op = new URL(e.url).pathname.slice(5), data = JSON.parse((e.init.body as string) || '{}')
      requests.push(op + ':' + (data.scope || '') + ':' + String(data.include_global))
      let result: unknown
      switch (op) {
        case 'model_status': {
          if (data.scope === 'global' && failGlobalStatus) {
            failGlobalStatus = false
            return { value: { ok: false, status: 503, headers: {},
              text: JSON.stringify({ error: { message: 'Model status unavailable' } }) } }
          }
          const config = {
            state: 'installed', model: { id: 'blink-multilingual', source: 'project' },
            models_directory: '/models', directory_source: 'global', min_cosine: 0.15,
            cutoff_source: 'catalog', vector_enabled: true, vector_source: 'default',
          }
          result = { scope: data.scope, configured: config, daemon: { state: 'running', pid: 123 },
            active: { ...config, state: 'ready', min_cosine: 0.6, cutoff_source: 'environment' } }
          break
        }
        case 'model_catalog': result = [{ id: 'blink', revision: 'rev', installed: true }]; break
        case 'model_job': result = {}; break
        case 'model_edit':
          if (data.scope === 'global') expect(data).toEqual({ scope: 'global', action: 'use', value: 'blink@rev' })
          else expect(data.action).toBe('inherit')
          result = {}; break
        case 'status':
          result = {
            binding: { scope: 'project:demo', include_global: true, session_id: 'desktop-chat' },
            daemon: { state: 'running' },
          }
          break
        case 'drafts':
          result = []
          break
        case 'browse':
          if (failRecent) return { value: { ok: false, status: 503, headers: {},
            text: JSON.stringify({ error: { message: 'Daemon unavailable' } }) } }
          result = { memories: data.scope === 'global' ? [] : [m] }
          break
        case 'history': {
          const focusedOnActive = data.id === m.id
          const neighbor = focusedOnActive ? n : m
          result = {
            memory: focusedOnActive ? m : n,
            status: focusedOnActive ? 'active' : 'invalidated',
            invalidation: focusedOnActive ? undefined : invalidation,
            related: [{
              id: neighbor.id,
              type: neighbor.type,
              scope: neighbor.scope,
              source: neighbor.source,
              excerpt: neighbor.text,
              status: focusedOnActive ? 'invalidated' : 'active',
              path: { ...path, direction: focusedOnActive ? 'forward' : 'reverse' },
            }],
          }
          break
        }
        case 'query':
          result = {
            matches: [{
              ...m,
              reason: { kind: 'relationship', steps: [{ ...path, direction: 'reverse' }] },
            }],
          }
          break
        case 'feedback':
          result = {
            events: [{
              action: 'used',
              author: 'person',
              source: 'review.md',
              recorded_at: m.recorded_at,
            }],
          }
          break
        case 'activity':
          expect(data.scope).toBe('project:demo')
          result = { sessions: data.after ? undefined : ['desktop-chat', 'earlier-chat', 'expired-chat'], next_cursor: data.after ? '' : 'page2',
            events: [{ kind: 'handoff_saved', at: m.recorded_at, revision: data.after ? 2 : 1, session_id: data.session_id }] }
          break
        case 'automation':
          result = automation
          break
        case 'policy':
          expect(data.enabled).toBe(true)
          automation.policy_source = 'session'
          if (data.setting === 'task_intent' || data.setting === 'prepare_result') {
            const setting = data.setting as 'task_intent' | 'prepare_result'
            automation.policy[setting] = true
            automation[setting === 'task_intent' ? 'task_intent_state' : 'prepare_result_state'] = 'awaiting_host'
          } else {
            expect(data.setting).toBe('paused')
            automation.policy.paused = true
            automation.retryable_pending = 0
            automation.task_intent_state = automation.prepare_result_state = 'paused'
          }
          result = automation
          break
        default:
          throw new Error(op)
      }
      return { value: { ok: true, status: 200, headers: {}, text: JSON.stringify({ result }) } }
    })
    await $.command.run({ command: 'bigbrain-explorer', args: '' })
    const ui = await $.ui.mount({ ...pane, surface: 'desktop' })
    const tree = JSON.stringify(await ui.drawn())
    expect(tree).toContain('Knowledge network · 2 memories · 1 relationship')
    expect(tree).toContain('&lt;local&gt;')
    expect(tree).not.toContain('#secret')
    // A click on the visible center node in the desktop preview opens its graph.
    await ui.resize({ columns: 40, rows: 10, in: 'network-input' })
    await ui.pointer({ type: 'down', button: 'left', x: 19, y: 4, in: 'network-input' })
    await ui.pointer({ type: 'up', button: 'left', x: 19, y: 4, in: 'network-input' })
    expect(await ui.find({ key: 'focus-memory' })).toBeDefined()
    await ui.press({ key: 'edge-r' })
    expect(await ui.find({ type: 'Text', text: 'link.md' })).toBeDefined()
    await ui.press({ key: 'feedback' })
    expect(await ui.find({ type: 'Text', text: /review.md/ })).toBeDefined()
    await ui.select({ key: 'node', value: 'n' })
    expect(await ui.find({ type: 'Text', text: 'Invalidated' })).toBeDefined()
    expect(await ui.find({ type: 'Text', text: invalidation.reason })).toBeDefined()
    await ui.press({ key: 'follow' })
    expect(await ui.find({ key: 'back-graph' })).toBeDefined()
    expect(await ui.find({ type: 'Text', text: 'Invalidated' })).toBeDefined()
    expect(await ui.find({ type: 'Text', text: invalidation.reason })).toBeDefined()
    expect(await ui.find({ type: 'Text', text: invalidation.source })).toBeDefined()
    await ui.select({ key: 'node', value: 'm' })
    expect(await ui.find({ type: 'Text', text: 'Active' })).toBeDefined()
    expect(await ui.find({ type: 'Text', text: invalidation.reason })).toBeUndefined()
    await ui.press({ key: 'memories' })
    await ui.select({ key: 'scope', value: 'project' })
    await ui.input({ key: 'search', text: 'transport', kind: 'submit' })
    expect(requests).toContain('query:project:demo:false')
    await ui.press({ key: 'm' })
    expect(await ui.find({ type: 'Text', text: 'Retrieval explanation' })).toBeDefined()
    expect(await ui.find({ type: 'Text', text: 'n → m' })).toBeDefined()
    await ui.select({ key: 'scope', value: 'global' })
    expect(await ui.find({ key: 'm' })).toBeUndefined()
    expect(requests).toContain('browse:global:false')
    await ui.press({ key: 'overview' })
    expect(await ui.find({ key: 'drafts' })).toBeUndefined()
    await ui.select({ key: 'scope', value: 'combined' })
    failRecent = true
    await ui.press({ key: 'activity' })
    expect(await ui.find({ type: 'Text', text: 'Daemon unavailable' })).toBeDefined()
    expect(await ui.find({ type: 'Text', text: 'SessionStart/startup' })).toBeDefined()
    expect(await ui.find({ type: 'Text', text: 'Recent activity' })).toBeDefined()
    await ui.select({ key: 'activity-session', value: 'earlier-chat' })
    await ui.press({ key: 'activity-more' })
    expect(await ui.find({ type: 'Text', text: 'Reviewed revision 2' })).toBeDefined()
    expect(await ui.find({ key: 'activity-more' })).toBeUndefined()
    await ui.select({ key: 'activity-session', value: 'expired-chat' })
    expect(await ui.find({ type: 'Text', text: /expired-chat/ })).toBeDefined()
    await ui.press({ key: 'settings' })
    expect(await ui.find({ type: 'Text', text: '[environment]' })).toBeDefined()
    await ui.press({ key: 'model-inherit' })
    expect(requests).toContain('model_edit:project:demo:undefined')
    expect(await ui.find({ type: 'Text', text: 'Built-in defaults' })).toBeDefined()
    await ui.press({ key: 'policy-task_intent' })
    expect(await ui.find({ type: 'Text', text: 'Waiting for UserPromptSubmit from this host' })).toBeDefined()
    expect(await ui.find({ key: 'policy-task_intent', text: 'On' })).toBeDefined()
    await ui.press({ key: 'policy-prepare_result' })
    expect(await ui.find({ key: 'policy-prepare_result', text: 'On' })).toBeDefined()
    expect(await ui.find({ type: 'Text', text: 'Saved session settings' })).toBeDefined()
    await ui.press({ key: 'pause' })
    expect(await ui.find({ key: 'pause', text: 'Resume session automation' })).toBeDefined()
    expect(await ui.find({ type: 'Text', text: 'Authorized handoffs awaiting save' })).toBeDefined()
    expect(await ui.find({ type: 'Text', text: 'Eligible for automatic retry here' })).toBeDefined()
    expect(await ui.find({ type: 'Text', text: 'bigbrain learning prepare --current-project --experience ID' })).toBeDefined()
    expect(await ui.find({ key: 'model-use-blink', text: 'Use for project' })).toBeDefined()
    await ui.select({ key: 'scope', value: 'global' })
    expect(await ui.find({ type: 'Text', text: 'Model status unavailable' })).toBeDefined()
    expect(await ui.find({ key: 'model-use-blink' })).toBeUndefined()
    expect(await ui.find({ key: 'pause' })).toBeUndefined()
    await ui.press({ key: 'model-refresh' })
    expect(await ui.find({ key: 'model-use-blink', text: 'Use globally' })).toBeDefined()
    await ui.press({ key: 'model-use-blink' })
    expect(requests).toContain('model_edit:global:undefined')
  },
)

test('inspects scoped experience, application, evidence and exact advice in the terminal pane', { timeoutMs: 30000 }, async ($, on) => {
  const scope = 'project:demo'
  const calls: string[] = []
  const episode = { id: 'e1', goal: 'Verify the installed package', task_id: 'release', started_at: '2026-01-01T00:00:00Z',
    context: { 'build.linkage': 'dynamic' }, producer: { agent: 'builder' } }
  const event = { id: 'ev1', state: 'applied', application_id: 'app1', knowledge_id: 'k1', knowledge_revision: 2,
    context_fingerprint: 'fp', transition_reason: 'Checked the installed library', recorded_at: episode.started_at }
  on('session.id', () => ({ value: 'chat' }))
  on('session.cwd', () => ({ value: '/project' }))
  on('ui.open', () => ({ value: { isPlaced: true } }))
  on('process.spawn', async function* () {
    yield { stream: 'stdout', text: 'http://127.0.0.1:9991/#token\n' }
    return { value: { code: 0, signal: null } }
  })
  on('http.fetch', (_, e) => {
    const op = new URL(e.url).pathname.slice(5)
    calls.push(op)
    const data = JSON.parse((e.init.body as string) || '{}')
    let result: unknown
    let error
    switch (op) {
      case 'status': result = { binding: { scope, session_id: 'chat' }, daemon: { state: 'running' } }; break
      case 'drafts': result = []; break
      case 'browse': result = { memories: [] }; break
      case 'experiences':
        expect(data).toEqual({ scope, limit: 10 })
        result = { experiences: [episode] }; break
      case 'experience':
        expect(data).toEqual({ scope, id: 'e1' })
        result = { experience: episode, attempts: [], assessments: [], applications: [event],
          candidates: [{ id: 'c1', status: 'candidate', statement: 'Unreviewed claim' }], evidence_ids: ['removed'] }; break
      case 'briefing':
        expect(data).toEqual({ scope, experience_id: 'e1', include_global: true, max_items: 5, max_content_bytes: 8192 })
        result = { content: 'Check linkage', content_bytes: 13, omitted_items: 1, coverage_state: 'INCOMPLETE',
          context_fingerprint: 'fp', reasons: ['RETRIEVAL_FALLBACK'],
          items: [{ knowledge_id: 'k1', revision: 2, disposition: 'conditional', reasons: ['CONTEXT_MISSING'], next_check: 'Supply OS' }] }; break
      case 'application':
        expect(data).toEqual({ scope, application_id: 'app1', event_id: '' })
        result = { events: [event] }; break
      case 'revision':
        expect(data).toEqual({ scope, knowledge_id: 'k1', revision: 2, include_global: false, knowledge_scope: scope })
        result = { revision: { knowledge_id: 'k1', revision: 2, lifecycle: 'superseded', approved_source: 'Release review' },
          support_status: 'unknown' }; break
      case 'evidence': error = { message: 'Evidence no longer exists in this project.' }; break
      default: throw Error(op)
    }
    return { value: { ok: !error, status: error ? 400 : 200, headers: {}, text: JSON.stringify({ result, error }) } }
  })
  await $.command.run({ command: 'bigbrain-explorer', args: '' })
  const ui = await $.ui.mount(pane)
  await ui.press({ key: 'learning' })
  await ui.press({ key: 'experience-e1' })
  expect(await ui.find({ type: 'Text', text: 'candidate · Unreviewed claim' })).toBeDefined()
  await ui.press({ key: 'briefing' })
  expect(await ui.find({ type: 'Text', text: /13 \/ 8192 UTF-8 bytes · 1 omitted/ })).toBeDefined()
  expect(await ui.find({ type: 'Text', text: 'conditional · CONTEXT_MISSING' })).toBeDefined()
  await ui.press({ key: 'application-ev1' })
  expect(await ui.find({ type: 'Text', text: 'Checked the installed library' })).toBeDefined()
  await ui.press({ key: 'revision-ev1' })
  expect(await ui.find({ type: 'Text', text: 'Release review' })).toBeDefined()
  await ui.press({ key: 'evidence-removed' })
  expect(await ui.find({ type: 'Text', text: /no longer exists/ })).toBeDefined()
  await ui.select({ key: 'scope', value: 'global' })
  expect(await ui.find({ key: 'learning' })).toBeUndefined()
  expect(await ui.find({ type: 'Text', text: 'Release review' })).toBeUndefined()
  expect(calls.filter(op => op === 'briefing').length).toBe(1)
})

test('queues exact knowledge decisions, retains a lost acknowledgement and publishes only the previewed fields', { timeoutMs: 30000 }, async ($, on) => {
  const scope = 'project:demo', session = 'review-chat'
  const proposal = { id: 'candidate', scope, lifecycle: 'candidate', statement: 'Check the package', source_snapshot: 'a'.repeat(64),
    applies_when: { field: 'target.os', op: 'eq', value: 'linux' }, excluded_when: [], verification_recipe: ['Run the install check'],
    rationale: 'The first release missed its dependency', supporting_evidence_ids: ['private-trace'], contrary_evidence_ids: [], base: { knowledge_id: 'prior-family', expected_revision: Number('9007199254740993') } }
  const revision = { scope, knowledge_id: 'family', revision: 1, lifecycle: 'qualified', statement: proposal.statement, approved_source: 'Private inspection' }
  const fields = JSON.stringify({knowledge_kind:'warning', statement:'Verify the public package.', applies_when:proposal.applies_when,
    excluded_when:[], verification_recipe:['Check the installed binary'], approved_source:'Public release notes',
    review:{reviewer:'reviewer',policy_version:'v1',reviewed_at:'2026-11-30T12:00:00Z'}})
  const attempts: string[] = []
  on('session.id', () => ({ value: session }))
  on('session.cwd', () => ({ value: '/review-demo' }))
  on('ui.open', () => ({ value: { isPlaced: true } }))
  on('process.spawn', async function* (_, e) {
    expect(e.argv.includes('--review')).toBe(true)
    yield { stream: 'stdout', text: 'http://127.0.0.1:9711/#secret\n' }
    return { value: { code: 0, signal: null } }
  })
  on('http.fetch', (_, e) => {
    const op = new URL(e.url).pathname.slice(5), q = JSON.parse((e.init.body as string) || '{}')
    let result: unknown
    switch (op) {
      case 'status': result = { binding: { scope, session_id: session }, daemon: { state: 'running', database_id: 'db' }, learning_review_writable: true }; break
      case 'browse': result = { memories: [] }; break
      case 'drafts': result = []; break
      case 'experiences': result = { experiences: [{ id: 'ep', goal: 'Deliver the package', task_id: 'release' }] }; break
      case 'experience': result = { experience: { id: 'ep', goal: 'Verify', task_id: 'release', producer: { agent: 'builder' }, context: {} },
        attempts: [], assessments: [], applications: [], candidates: [{ id: proposal.id, status: 'candidate', statement: proposal.statement, knowledge_id: 'family', revision: 1 }], evidence_ids: [] }; break
      case 'review_candidate': result = { candidate: proposal, expected_review_id: null, expected_revision_text: '9007199254740993', base_evidence: { supporting_evidence_ids: ['retired-proof'], required_support_count: 2, contrary_evidence_ids: [] }, evidence_status: { 'private-trace': 'invalidated', 'retired-proof': 'uninspected' }, candidate_json: JSON.stringify(proposal).replace('9007199254740992','9007199254740993') }; break
      case 'revision': result = { revision, support_status: 'current' }; break
      case 'publication_preview':
        expect(q.request_json).toContain(fields)
        result = { knowledge_id: 'family', expected_revision_text: '1', source_snapshot: 'b'.repeat(64), public_fields_json: fields }; break
      case 'review_batch':
        expect([q.scope, q.session_id, q.database_id]).toEqual([scope,session,'db'])
        attempts.push(JSON.stringify(q.items))
        if (attempts.length === 1) return { value: { ok: false, status: 503, headers: {}, text: '' } }
        result = { items: q.items.map((i: {id:string,operation:string,request_json:string,approve?:boolean}) => {
          if (i.operation === 'publish') {
            expect(i.approve).toBe(true)
            expect(i.request_json).toContain(fields)
            expect(i.request_json.includes('private-trace')).toBe(false)
            return { id: i.id, result: { id: 'global-family', replayed: false } }
          }
          expect(i.operation).toBe('revise')
          expect(i.request_json).toContain('"expected_revision":9007199254740993')
          expect(JSON.parse(i.request_json).review.reviewer).toBe('reviewer')
          return { id: i.id, result: { id: 'local-review', replayed: true } }
        }) }; break
      default: throw Error(op)
    }
    return { value: { ok: true, status: 200, headers: {}, text: JSON.stringify({ result }) } }
  })
  await $.command.run({ command: 'bigbrain-explorer', args: 'review' })
  const ui = await $.ui.mount(pane)
  await ui.press({ key: 'learning' })
  await ui.press({ key: 'experience-ep' })
  await ui.press({ key: 'review-candidate-candidate' })
  expect(await ui.find({ type: 'Text', text: 'private-trace · invalidated' })).toBeDefined()
  expect(await ui.find({ type: 'Text', text: /retired-proof · uninspected/ })).toBeDefined()
  await ui.input({ key: 'knowledge-reviewer', text: 'reviewer', kind: 'submit' })
  await ui.input({ key: 'knowledge-policy', text: 'v1', kind: 'submit' })
  await ui.input({ key: 'knowledge-rationale', text: 'Observed the install result', kind: 'submit' })
  await ui.press({ key: 'queue-revise' })
  await ui.press({ key: 'submit-reviews' })
  await ui.press({ key: 'submit-reviews' })
  expect(attempts[0]).toBe(attempts[1])
  expect(await ui.find({ type: 'Text', text: 'local-review' })).toBeDefined()
  await ui.press({ key: 'back-episode' })
  await ui.press({ key: 'revision-candidate' })
  await ui.press({ key: 'public-projection' })
  await ui.input({ key: 'public-fields', text: fields, kind: 'submit' })
  await ui.press({ key: 'preview-fields' })
  expect(await ui.find({ type: 'Text', text: fields })).toBeDefined()
  await ui.press({ key: 'approve-publication' })
  await ui.press({ key: 'submit-reviews' })
  expect(await ui.find({ type: 'Text', text: 'global-family' })).toBeDefined()
})

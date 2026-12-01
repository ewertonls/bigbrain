import { request, startDaemon } from './viewer.js'
import { modelActions } from './models.js'
import { neighborhood } from './network.js'
import { learningActions } from './learning.js'

// Each controller belongs to one open pane. All reads use the same selection;
// draft and policy operations stay pinned to the originating session.
export function workspace($, p) {
  const api = (op, args) => request($, p, op, args)
  const models = modelActions(p, api)
  const learn = learningActions(p, api)
  const read = (op, args) =>
    api(op, {
      scope: p.scope === 'global' ? 'global' : p.binding.scope,
      include_global: p.scope === 'combined',
      ...args,
    })
  const recent = (limit, after = '') => read('browse', { limit, after })
  const history = (id, limit, after = '') => read('history', { id, limit, after })

  async function overview() {
    const [batch, drafts] = await Promise.all([
      recent(6),
      p.scope === 'global' ? [] : api('drafts', {}).catch(() => null),
    ])
    const histories = await Promise.all(batch.memories.slice(0, 3).map((m) => history(m.id, 5)))
    p.recent = batch.memories
    p.hasMore = !!batch.next_cursor
    p.network = neighborhood(histories)
    p.previewRoots = new Map(
      histories.flatMap((h) => h.related.map((item) => [item.path.relationship_id, h.memory.id])),
    )
    p.seed = (histories.find((h) => h.related.length) || histories[0])?.memory.id
    p.pending = drafts?.filter((d) => !['saved', 'dismissed'].includes(d.status)).length
    p.page = 'overview'
  }
  async function memories(term = '', after = '') {
    const batch = term
      ? await read('query', { text: term, mode: 'hybrid', limit: 20 })
      : await recent(12, after)
    p.memories = batch.matches || batch.memories || []
    p.term = term
    p.after = after
    p.next = batch.next_cursor
    p.fallback = batch.fallback
    p.page = 'memories'
  }
  async function graph(id, after = '') {
    const choices = await recent(8)
    const focus = id || choices.memories[0]?.id
    const h = focus ? await history(focus, 6, after) : null
    p.network = neighborhood(h ? [h] : [])
    p.choices = new Map(choices.memories.map((m) => [m.id, m]))
    for (const [key, node] of p.network.nodes) p.choices.set(key, node)
    p.seed = focus
    p.history = h
    p.edge = null
    p.selected = focus
    p.feedback = null
    p.zoom = 1
    p.panX = p.panY = 0
    p.page = 'graph'
  }
  async function activity(session = p.session, more = false) {
    const history = (after) => api('activity', { scope: p.binding.scope, session_id: session, after })
    if (more) {
      const next = await history(p.activityNext)
      p.historyEvents.push(...next.events)
      p.activityNext = next.next_cursor
      return
    }
    const [page, batch, hooks] = await Promise.allSettled([
      p.scope === 'global' ? null : history(''), recent(20),
      p.scope === 'combined' ? api('automation', {}) : null,
    ])
    const first = page.status === 'fulfilled' ? page.value : null
    p.activityRecall = hooks.status === 'fulfilled' ? hooks.value : null
    p.historyError = page.status === 'rejected' ? page.reason.message : ''
    p.activitySession = session
    p.activitySessions = [...new Set([session, ...(first?.sessions || [])])].filter(Boolean)
    p.historyEvents = first?.events || []
    p.activityNext = first?.next_cursor
    const events = []
    p.recentErrors = []
    if (batch.status === 'fulfilled') {
      for (const memory of batch.value.memories) {
        events.push({ at: memory.recorded_at, title: 'Memory recorded', memory })
      }
    } else {
      p.recentErrors.push(batch.reason.message)
    }
    if (hooks.status === 'fulfilled') {
      for (const [hook, at] of Object.entries(hooks.value?.hooks || {})) {
        events.push({ at, title: 'Hook observed', detail: hook })
      }
    } else {
      p.recentErrors.push(hooks.reason.message)
    }
    p.events = events.sort((a, b) => Date.parse(b.at) - Date.parse(a.at))
    p.page = 'activity'
  }
  async function settings() {
    p.page = 'settings'
    await models.refresh()
    p.automation = p.scope === 'global' ? null : await api('automation', {})
    p.preview = ''
  }
  async function drafts() {
    p.drafts = await api('drafts', {})
    p.page = 'drafts'
  }
  return {
    models,
    learn,
    learning: () => learn.list(),
    async start() {
      await startDaemon($, p)
      await settings()
    },
    overview,
    memories,
    graph,
    activity,
    settings,
    drafts,
    async scope(value) {
      if (value === p.scope) return
      const page = p.page
      p.scope = value
      p.modelStatus = null
      p.automation = null
      p.picker = null
      p.install = null
      p.trail = []
      p.term = ''
      // Remove the previous scope's rows even when the next read fails.
      p.page = 'loading'
      if (page === 'memories' || page === 'detail') return memories()
      if (page === 'settings') return settings()
      if (page === 'graph') return graph()
      if (page === 'activity') return activity()
      if (['episode', 'learning'].includes(page) && value !== 'global') return learn.list()
      return overview()
    },
    detail(memory) {
      p.detailFrom = p.page
      p.detail = memory
      p.copyText = ''
      p.page = 'detail'
    },
    async follow(id) {
      const previous = p.seed
      await graph(id)
      if (previous && previous !== id) p.trail.push(previous)
    },
    async backGraph() {
      const id = p.trail.at(-1)
      await graph(id)
      p.trail.pop()
    },
    async selectNode(id) {
      p.selected = id
      p.edge = null
      p.feedback = null
      const node = p.network.nodes.get(id)
      if (id !== p.seed && node.status === 'invalidated' && !node.invalidation) {
        // Related memories carry their status. The reason belongs to their own history.
        const detail = await history(id, 1)
        node.status = detail.status
        node.invalidation = detail.invalidation
      }
    },
    selectEdge(edge) {
      p.edge = edge
      p.feedback = null
    },
    async feedback(after = '') {
      p.feedback = await read('feedback', { relationship_id: p.edge.relationship_id, limit: 5, after })
    },
    async policy(setting, enabled) {
      p.automation = await api('policy', { setting, enabled })
      p.preview = ''
    },
    async preview() {
      const result = await api('preview', {})
      p.preview = result.text || 'No memories selected.'
    },
    async review(op, draft, content) {
      await api(op, { id: draft.id, revision: draft.revision, content })
      await drafts()
    },
    async copy(value, surface) {
      const result = await $.ui.copy({ text: value, surface })
      p.copyText = result.isCopied ? '' : value
    },
  }
}

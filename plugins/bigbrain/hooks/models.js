// Model state comes from the viewer serving this pane and its pinned workspace.
export function modelActions(p, api) {
  const selectedScope = () => p.scope === 'global' ? 'global' : p.binding.scope
  const call = (op, args = {}) => api('model_' + op, { scope: selectedScope(), ...args })
  async function catalogSearch(value) {
    try {
      const models = await call('catalog', { value })
      p.catalogProblem = ''
      return models
    } catch (err) {
      p.catalogProblem = String(err.message || err)
      return []
    }
  }
  async function refresh() {
    const scope = selectedScope()
    const [status, catalog, job] = await Promise.all([
      call('status'), catalogSearch(p.modelTerm || ''), call('job'),
    ])
    if (p.closed || scope !== selectedScope()) return
    p.modelStatus = status
    p.daemon = status.daemon.state
    p.catalog = catalog
    p.install = job
  }
  async function progress() {
    const job = p.install
    if (!job?.id || job.state !== 'running') return false
    const next = await call('job')
    if (p.closed || p.page !== 'settings' || p.install !== job) return false
    if (next.state !== 'running') await refresh()
    else p.install = next
    return next.state !== job.state || next.phase !== job.phase || next.file !== job.file || next.received !== job.received
  }
  return {
    refresh, progress,
    async search(value) {
      p.modelTerm = value.trim()
      p.catalog = await catalogSearch(p.modelTerm)
    },
    async save(scope, action, value = '') {
      if (action !== 'dir' && (scope !== selectedScope() || scope !== p.modelStatus?.scope)) {
        throw new Error('The selected scope changed. Refresh model settings.')
      }
      await call('edit', { scope, action, value })
      p.picker = null
      await refresh()
    },
    async browse(value = '') { p.picker = await call('directories', { value }) },
    async install(value) { p.install = await call('install', { value }) },
    async cancel() {
      p.install = await call('cancel', { job: p.install.id })
      if (p.install.state === 'running') await progress()
      else await refresh()
    },
  }
}

export function modelControls(p, { heading, txt, muted, button, select, input, col, row }, ui) {
  const a = p.actions.models
  const result = p.modelStatus
  const global = result.scope === 'global'
  const body = [heading('Embedding model'), button('model-refresh', 'Refresh status', a.refresh)]
  function card(title, c, info) {
    const rows = [row([heading(title), muted(c?.state || (result.daemon.state === 'stopped' ? 'disconnected' : 'unavailable'))])]
    if (c) {
      const m = c.model
      const field = (name, value, source) => row([txt(name + ' · ' + value), muted('[' + source + ']')])
      rows.push(field('Model', m.id || m.format || (m.path ? 'Local model' : 'None selected'), m.source))
      for (const [label, value] of [['Repository', m.repo], ['Revision', m.revision], ['Model path', m.path]]) {
        if (value) rows.push(field(label, value, label === 'Model path' ? m.path_source : m.identity_source))
      }
      rows.push(field('Models directory', c.models_directory || 'Unavailable', c.directory_source),
        field('Min. cosine', c.min_cosine ?? 'Unset', c.cutoff_source),
        field('Vector index', c.vector_enabled ? 'Enabled' : 'Disabled', c.vector_source))
      if (c.fallback) rows.push(txt('Associative fallback · ' + c.fallback))
      if (c.problem) rows.push(txt(c.problem))
    }
    if (info) rows.push(muted(info))
    return col(rows, { borderStyle: 'round', borderColor: '#555555', paddingX: 1 })
  }
  body.push(card('Configured intent', result.configured),
    card('Active daemon', result.active, result.active ? 'PID ' + result.daemon.pid : result.problem || 'No live model status.'))
  if (global) {
    if (result.configured.model.source === 'global') body.push(button('model-reset', 'Clear global model', () => a.save(result.scope, 'reset')))
  } else {
    body.push(button('model-inherit', 'Inherit global model', () => a.save(result.scope, 'inherit'), {
      disabled: result.configured.model.source !== 'project',
    }))
  }
  body.push(heading('Model catalog'), input('model-search', 'Search model catalog', p.modelTerm || '', a.search))
  for (const m of p.catalog) {
    body.push(row([txt(m.id), muted(m.installed ? '[installed]' : m.problem ? '[incompatible]' : '[available]')]),
      muted(m.repo + ' · ' + m.revision))
    if (m.problem) body.push(txt(m.problem + '. Move the damaged revision aside before reinstalling.'))
    else if (m.installed) body.push(button('model-use-' + m.id, global ? 'Use globally' : 'Use for project',
      () => a.save(result.scope, 'use', m.id + '@' + m.revision)))
    else body.push(button('model-install-' + m.id, 'Install model', () => a.install(m.id), { disabled: p.install?.state === 'running' }))
  }
  if (!p.catalog.length) body.push(muted(p.catalogProblem || 'No matching models.'))
  const job = p.install
  if (job.id) {
    body.push(txt('Installation · ' + (job.state === 'running' ? job.phase : job.state)), muted(job.model + ' · ' + job.directory))
    if (job.state === 'running') body.push(ui.Client({
      key: 'model-transfer', module: './install-progress.js', height: 1, width: '100%',
      props: { job: job.id, label: [job.file, job.received + ' / ' + job.total + ' bytes'].filter(Boolean).join(' · ') },
    }), button('model-progress', 'Refresh progress', a.progress), button('model-cancel', 'Cancel installation', a.cancel))
    if (job.problem) body.push(txt(job.problem))
  }
  body.push(heading('Global models directory'), txt(result.configured.models_directory),
    button('model-directory', 'Choose directory', () => a.browse()),
    button('model-default-dir', 'Reset to default', () => a.save('global', 'dir')))
  if (p.picker) {
    const d = p.picker
    body.push(txt(d.path), button('model-parent', 'Parent directory', () => a.browse(d.parent)))
    if (d.children.length) body.push(select('model-children', '', d.children.map((name) => ({ value: name, label: name })),
      (name) => a.browse(d.path.replace(/\/$/, '') + '/' + name), 'Subdirectory'))
    body.push(input('model-path', 'Absolute models directory', d.path, (path) => a.save('global', 'dir', path)),
      button('model-choose', 'Use this directory', () => a.save('global', 'dir', d.path)),
      button('model-close-picker', 'Close picker', () => { p.picker = null }))
  }
  return body
}

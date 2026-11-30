// The browser viewer and the Codex panel use the same model operations.
async function mountModelSettings(host, api, scope, current, daemonStatus) {
  const call = (op, args = {}) => api("model_" + op, { scope, ...args });
  const refresh = action("Refresh status", refreshSettings, "text-button");
  const status = section("Embedding model", refresh);
  const cards = element("div", null, "model-cards");
  status.append(cards);
  const search = element("input");
  search.type = "search";
  search.placeholder = "Alias, repository or language";
  search.setAttribute("aria-label", "Search model catalog");
  const catalog = section("Model catalog");
  const results = element("div");
  const transfer = element("div", null, "transfer");
  transfer.setAttribute("role", "status");
  const form = element("form", null, "actions");
  const submit = element("button", "Search");
  form.append(search, submit);
  form.onsubmit = async (event) => {
    event.preventDefault();
    try { await loadCatalog(); } catch (e) { el("notice").textContent = e.message; }
  };
  catalog.append(form, results, transfer);
  const directory = section("Global models directory");
  const location = element("p", null, "model-path");
  const picker = element("div", null, "directory-picker");
  const controls = element("div", null, "actions");
  controls.append(
    action("Choose directory", () => chooseDirectory("")),
    action("Reset to default", () => save("dir", "", "global"), "text-button"),
  );
  directory.append(location, controls, picker);
  host.append(status, catalog, directory);
  let jobGeneration = 0, catalogGeneration = 0, statusGeneration = 0;
  let displayedJob, transferTitle, progressBar, progressText;

  function configCard(title, config, detail, unavailable) {
    const card = element("article", null, "model-card");
    const header = element("div", null, "heading");
    const badge = element("span", config?.state || unavailable, "model-badge");
    badge.dataset.state = badge.textContent;
    header.append(element("h3", title), badge);
    card.append(header);
    if (!config) {
      card.append(element("p", detail || "No live model status. Start the daemon to see its active settings."));
      return card;
    }
    const rows = element("dl");
    function row(label, value, source) {
      const cell = element("dd", value);
      if (source) {
        const badge = element("span", source, "source-badge");
        badge.dataset.source = source;
        cell.append(badge);
      }
      rows.append(element("dt", label), cell);
    }
    const m = config.model;
    row("Model", m.id || m.format || (m.path ? "Local model" : "None selected"), m.source);
    if (m.repo) row("Repository", m.repo, m.identity_source);
    if (m.revision) row("Revision", m.revision, m.identity_source);
    if (m.path) row("Model path", m.path, m.path_source);
    row("Models directory", config.models_directory || "Unavailable", config.directory_source);
    row("Min. cosine", String(config.min_cosine ?? "Unset"), config.cutoff_source);
    row("Vector index", config.vector_enabled ? "Enabled" : "Disabled", config.vector_source);
    card.append(rows);
    if (detail) card.append(element("small", detail));
    if (config.fallback) card.append(element("p", "Associative fallback · " + config.fallback));
    if (config.problem) card.append(element("p", config.problem));
    return card;
  }
  async function loadStatus() {
    const gen = ++statusGeneration;
    const next = await call("status");
    if (!current() || gen !== statusGeneration) return;
    daemonStatus(next.daemon.state);
    cards.replaceChildren(
      configCard("Configured intent", next.configured),
      configCard("Active daemon", next.active, next.active ? "PID " + next.daemon.pid : next.problem,
        next.daemon.state === "stopped" ? "disconnected" : "unavailable"),
    );
    const reset = scope === "global" ? "reset" : "inherit";
    const button = action(reset === "inherit" ? "Inherit global model" : "Clear global model", () => save(reset, ""));
    button.disabled = next.configured.model.source !== (scope === "global" ? "global" : "project");
    cards.firstElementChild.append(button);
    location.textContent = next.configured.models_directory;
  }
  async function save(action, value, target = scope) {
    await call("edit", { action, value, scope: target });
    if (!current()) return;
    picker.replaceChildren();
    await Promise.all([loadStatus(), loadCatalog()]);
  }
  async function chooseDirectory(value) {
    const d = await call("directories", { value });
    if (!current()) return;
    const path = element("input");
    path.setAttribute("aria-label", "Absolute models directory");
    path.value = d.path;
    const children = element("select");
    children.setAttribute("aria-label", "Subdirectory");
    children.append(new Option("Select a subdirectory…", ""));
    for (const name of d.children) children.append(new Option(name, name));
    children.onchange = () => {
      if (children.value) chooseDirectory(d.path.replace(/\/$/, "") + "/" + children.value)
        .catch((e) => el("notice").textContent = e.message);
    };
    const actions = element("div", null, "actions");
    actions.append(action("Parent directory", () => chooseDirectory(d.parent)), children);
    picker.replaceChildren(actions, path, action("Use this directory", () => save("dir", path.value, "global")),
      action("Close picker", () => picker.replaceChildren(), "text-button"));
  }
  async function loadCatalog() {
    const gen = ++catalogGeneration;
    let models;
    try {
      models = await call("catalog", { value: search.value.trim() });
    } catch (e) {
      if (current() && gen === catalogGeneration) results.replaceChildren(element("p", e.message));
      return;
    }
    if (!current() || gen !== catalogGeneration) return;
    results.replaceChildren();
    if (!models.length) results.append(element("p", "No matching models."));
    for (const m of models) {
      const item = element("article", null, "catalog-model");
      const title = element("div", null, "heading");
      title.append(element("strong", m.id), element("span", m.installed ? "installed" : m.problem ? "incompatible" : "available", "model-badge"));
      item.append(title, element("small", m.repo + " · " + m.revision));
      if (m.problem) item.append(element("p", m.problem + ". Move the damaged revision aside before reinstalling."));
      const button = m.installed
        ? action(scope === "global" ? "Use globally" : "Use for project", () => save("use", m.id + "@" + m.revision))
        : action("Install model", async () => watchJob(await call("install", { value: m.id })));
      if (!m.installed && !m.problem) button.dataset.install = "";
      button.disabled = !!m.problem || (!m.installed && displayedJob?.state === "running");
      item.append(button);
      results.append(item);
    }
  }
  function watchJob(job) {
    const gen = ++jobGeneration;
    if (!current()) return;
    for (const button of results.querySelectorAll("[data-install]")) button.disabled = job.state === "running";
    if (!job.id) {
      displayedJob = null;
      transfer.replaceChildren();
      return;
    }
    if (displayedJob?.id !== job.id || displayedJob.state !== job.state) {
      transferTitle = element("strong");
      transfer.replaceChildren(transferTitle, element("small", job.model + " · " + job.directory));
      if (job.problem) transfer.append(element("p", job.problem));
      if (job.state === "running") {
        progressBar = element("progress");
        progressBar.setAttribute("aria-label", "Model installation");
        progressText = element("small");
        transfer.append(progressBar, progressText,
          action("Cancel installation", async () => watchJob(await call("cancel", { job: job.id }))));
      }
    }
    const label = "Installation · " + (job.state === "running" ? job.phase : job.state);
    if (transferTitle.textContent !== label) transferTitle.textContent = label;
    displayedJob = job;
    if (job.state !== "running") return;
    if (job.total) {
      progressBar.max = job.total;
      progressBar.value = job.received;
    }
    const bytes = [job.file, job.received + " / " + job.total + " bytes"].filter(Boolean).join(" · ");
    if (progressText.textContent !== bytes) progressText.textContent = bytes;
    setTimeout(async () => {
      if (!current() || gen !== jobGeneration) return;
      try {
        const next = await call("job");
        if (!current() || gen !== jobGeneration) return;
        watchJob(next);
        if (next.state !== "running") await Promise.all([loadCatalog(), loadStatus()]);
      } catch (e) { if (current()) el("notice").textContent = e.message; }
    }, 400);
  }
  async function refreshSettings() {
    const gen = ++jobGeneration;
    const job = await call("job");
    if (!current()) return;
    if (gen === jobGeneration) watchJob(job);
    el("notice").textContent = "";
    await Promise.all([loadStatus(), loadCatalog()]);
  }
  await refreshSettings();
}

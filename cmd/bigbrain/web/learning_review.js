function reviewInput(form, label, model, name, tag = "input") {
  const wrapper = element("label", label), input = element(tag);
  input.value = model[name] || "";
  input.oninput = () => {
    model[name] = input.value;
  };
  wrapper.append(input);
  form.append(wrapper);
  return input;
}

function reviewMessage() {
  const p = element("p");
  p.setAttribute("role", "status");
  p.tabIndex = -1;
  return p;
}

function reviewRequest(fields, ordinal, projection) {
  const parts = [JSON.stringify(fields).slice(1, -1)];
  if (ordinal !== undefined) {
    parts.push('"expected_revision":' + reviewOrdinal(ordinal));
  }
  if (projection !== undefined) parts.push('"public_fields":' + projection);
  return "{" + parts.join(",") + "}";
}

function learningReviews(api, status) {
  const scope = status.binding.scope,
    sessionID = status.binding.session_id,
    optedIn = !!(sessionID && status.learning_review_writable),
    drafts = new Map(),
    entries = new Map();
  // Unrecognized errors, interrupted calls and malformed receipts can all
  // follow a committed write. Preserve its key until an exact retry resolves it.
  const refused = new Set([
    "INVALID_REQUEST",
    "INVALID_SCOPE",
    "REVIEW_REQUIRED",
    "NOT_FOUND",
    "STALE_REVISION",
    "STALE_SNAPSHOT",
    "RESOURCE_DELETED",
    "IDEMPOTENCY_CONFLICT",
  ]);
  let databaseID = status.daemon.database_id,
    writable = optedIn && !!databaseID,
    sending = false,
    updateQueue;

  // A successful source read may have started the daemon after bootstrap.
  // A queue takes its identity once, including across overlapping reads.
  async function bindAfterRead() {
    if (!optedIn || databaseID) return;
    const loaded = await api("status");
    if (
      loaded.binding.scope !== scope ||
      loaded.binding.session_id !== sessionID ||
      !loaded.learning_review_writable
    ) {
      throw new Error(
        "The review session changed. Reopen Explorer for the original project.",
      );
    }
    const id = loaded.daemon.database_id;
    if (!id || (databaseID && databaseID !== id)) {
      throw new Error(
        "The review database could not be confirmed. Try again with the original database.",
      );
    }
    databaseID = id;
    writable = true;
  }

  function draft(id) {
    if (!drafts.has(id)) drafts.set(id, {});
    return drafts.get(id);
  }
  function enqueue(key, item, label, route) {
    if (!writable || sending) throw new Error("Review writes are unavailable.");
    const old = entries.get(key);
    if (old && !old.replaceable) {
      throw new Error(
        "Inspect the existing request in the review queue first.",
      );
    }
    entries.set(key, {
      item,
      label,
      route,
      selected: true,
      state: "Queued",
      replaceable: true,
    });
  }

  async function candidate(
    body,
    route,
    { live, open, evidence, revisionLink },
  ) {
    const slot = "candidate:" + route.id, model = draft(slot);
    // Navigating back from the evidence keeps the reviewed snapshot pinned.
    // Only an explicit refresh replaces the compare-and-set fields.
    if (!model.data || route.refresh) {
      const data = await api("review_candidate", {
        scope,
        proposal_id: route.id,
      });
      if (!live()) return;
      if (data.candidate?.id !== route.id || data.candidate.scope !== scope) {
        throw new Error(
          "Candidate identity differs from the selected project.",
        );
      }
      await bindAfterRead();
      if (!live()) return;
      // A refreshed predecessor can receive a new decision. Keep the previous
      // receipt in the queue history without releasing an unconfirmed write.
      const previous = entries.get(slot);
      if (route.refresh && previous?.complete) {
        entries.delete(slot);
        entries.set("receipt:" + previous.item.id, previous);
      }
      model.data = data;
      delete route.refresh;
    }
    const data = model.data, c = data.candidate, base = c.base;
    const proposed = reviewFields(data.candidate_json);
    proposed.set("approved_source", JSON.stringify(c.producer.source));
    const before = data.base_json ? revisionFields(data.base_json) : new Map();
    if (data.base_evidence) {
      for (const key of ["supporting_evidence_ids", "contrary_evidence_ids"]) {
        before.set(key, JSON.stringify(data.base_evidence[key]));
      }
    }
    body.append(
      element("h2", c.statement),
      facts([
        ["Proposal", c.id],
        ["Destination", scope],
        ["Lifecycle", c.lifecycle],
        ["Status", c.status],
        ["Source experience", c.experience_id],
        ["Producer", c.producer.agent],
        ["Producer source", c.producer.source],
        ["Producer rationale (interpretation)", c.rationale],
        ["Source snapshot", c.source_snapshot],
        ["Expected prior review", data.expected_review_id || "First review"],
        ["Knowledge family", base?.knowledge_id],
        [
          "Expected revision",
          data.expected_revision_text || "First qualification",
        ],
      ]),
    );
    if (base && data.base_json) {
      body.append(revisionLink(base.knowledge_id, data.expected_revision_text));
    }
    if (data.base_status === "unavailable") {
      body.append(element("p", "The exact base revision is unavailable."));
    }
    body.append(
      reviewDiff(
        before,
        proposed,
        base ? "Revision " + data.expected_revision_text : "Before proposal",
        "Proposed",
      ),
    );
    if (data.current_json) {
      const current = revisionFields(data.current_json);
      body.append(
        element(
          "h2",
          "Intervening head · revision " + data.current_revision_text,
        ),
        revisionLink(base.knowledge_id, data.current_revision_text),
        reviewDiff(before, current, "Candidate base", "Current revision"),
      );
    }
    for (
      const [name, ids, count] of [
        ["Supporting", c.supporting_evidence_ids, c.required_support_count],
        ["Contrary", c.contrary_evidence_ids, c.required_contrary_count],
      ]
    ) {
      evidence(body, ids, name + " evidence", data.evidence_status);
      if ((ids?.length || 0) < count) {
        body.append(
          element(
            "p",
            name + " evidence missing from the original " + count +
              " references.",
          ),
        );
      }
    }
    if (base && !data.base_evidence) {
      body.append(
        element("p", "Original evidence for the base revision is unavailable."),
      );
    }
    for (const prior of c.reviews || []) {
      body.append(
        facts([
          ["Recorded decision", prior.decision],
          ["Reviewer", prior.reviewer],
          ["Rationale", prior.rationale],
          ["Reviewed", learningTime(prior.reviewed_at)],
        ]),
      );
    }
    if (c.reviews_truncated) {
      body.append(element("p", "Earlier reviews are outside this read."));
    }
    const refresh = action(
      "Refresh review",
      () =>
        open({ name: "Candidate review", id: route.id, refresh: true }, true),
    );
    body.append(refresh);
    if (!writable) {
      body.append(
        element(
          "p",
          "Read-only review. A writable session is required to record a decision.",
        ),
      );
      return;
    }
    const form = element("form", null, "briefing-form"),
      select = element("select"),
      label = element("label", "Review decision");
    select.add(new Option("Choose a decision", ""));
    for (
      const [value, text] of [
        [
          base ? "revise" : "accept",
          base ? "Apply revision" : "Accept locally",
        ],
        ["reject", "Reject"],
        ["narrow", "Request narrower scope"],
        ["dispute", "Dispute"],
      ]
    ) select.add(new Option(text, value));
    select.value = model.decision || "";
    label.append(select);
    form.append(label);
    const rationale = reviewInput(
      form,
      "Review rationale",
      model,
      "rationale",
      "textarea",
    );
    const reviewer = reviewInput(form, "Reviewer", model, "reviewer");
    const policy = reviewInput(form, "Policy version", model, "policy");
    select.required = reviewer.required = policy.required = true;
    function decisionChanged() {
      model.decision = select.value;
      rationale.closest("label").hidden = select.value === "revise";
      rationale.required = select.value !== "revise";
    }
    select.onchange = decisionChanged;
    decisionChanged();
    const submit = element("button", "Add to review queue"),
      message = reviewMessage();
    form.append(submit, message);
    form.onsubmit = (event) => {
      event.preventDefault();
      try {
        const key = crypto.randomUUID(), decision = select.value;
        const review = {
          reviewer: model.reviewer,
          policy_version: model.policy,
          reviewed_at: new Date().toISOString(),
        };
        const fields = {
          scope,
          key,
          proposal_id: route.id,
          source_snapshot: c.source_snapshot,
        };
        const operation = decision === "revise" ? "revise" : "qualify";
        const request = operation === "revise"
          ? reviewRequest({
            ...fields,
            knowledge_id: base.knowledge_id,
            review,
            revert_revision: null,
          }, data.expected_revision_text)
          : JSON.stringify({
            ...fields,
            ...review,
            expected_review_id: data.expected_review_id,
            decision,
            rationale: model.rationale,
          });
        enqueue(
          slot,
          { id: key, operation, request_json: request },
          select.selectedOptions[0].text + " · " + c.statement,
          { name: "Candidate review", id: route.id },
        );
        open({ name: "Review queue" });
      } catch (err) {
        message.textContent = err.message;
        message.focus();
      }
    };
    body.append(form);
  }

  function publication(body, route, { live, open }) {
    const ordinal = reviewOrdinal(route.ordinal),
      slot = "publication:" + route.id + ":" + ordinal,
      model = draft(slot),
      origin = { scope, knowledge_id: route.id };
    if (route.privateRead) model.privateRead = route.privateRead;
    const privateBox = section("Private working context");
    privateBox.append(
      facts([
        ["Private source family", route.id],
        ["Private source scope", scope],
        ["Expected source revision", ordinal],
        ["Private statement", model.privateRead?.revision.statement],
        [
          "Approved private source",
          model.privateRead?.revision.approved_source,
        ],
        ["Approval rationale", model.privateRead?.review?.rationale],
        ["Source proposal", model.privateRead?.review?.proposal_id],
        ["Support at inspection", model.privateRead?.support_status],
      ]),
    );
    body.append(privateBox, element("h2", "Public content for other projects"));
    const form = element("form", null, "briefing-form"),
      editor = reviewInput(
        form,
        "Public fields JSON",
        model,
        "projection",
        "textarea",
      ),
      preview = element("button", "Preview exact public fields"),
      message = reviewMessage(),
      publicBox = element("div");
    editor.required = true;
    editor.rows = 10;
    editor.spellcheck = false;
    editor.placeholder =
      "knowledge_kind, statement, applies_when, excluded_when, verification_recipe, approved_source, review; procedure when applicable";
    let generation = 0;
    function withdrawQueuedApproval() {
      const entry = entries.get(slot);
      if (entry?.state === "Queued" && entry.replaceable) entries.delete(slot);
    }
    editor.oninput = () => {
      model.projection = editor.value;
      model.preview = null;
      model.approved = new Set();
      generation++;
      preview.disabled = false;
      publicBox.replaceChildren();
      message.textContent = "";
      // An edited public projection must be previewed and approved again.
      withdrawQueuedApproval();
    };
    form.append(preview, message);
    body.append(form, publicBox);
    function display() {
      publicBox.replaceChildren();
      if (!model.preview) return;
      const p = model.preview,
        fields = reviewFields(p.public_fields_json),
        approvals = model.approved;
      const exact = section("Exact public projection");
      const add = action("Add publication to review queue", () => {
        const key = crypto.randomUUID(),
          request = reviewRequest(
            { ...origin, key, source_snapshot: p.source_snapshot },
            ordinal,
            p.public_fields_json,
          );
        enqueue(
          slot,
          {
            id: key,
            operation: "publish",
            approve: true,
            request_json: request,
          },
          "Publish · " + reviewValue(fields.get("statement")),
          { name: "Preview publication", id: route.id, ordinal },
        );
        open({ name: "Review queue" });
      });
      function enable() {
        add.disabled = !writable || approvals.size !== fields.size ||
          !fields.size;
      }
      for (const [name, raw] of fields) {
        const row = element("article", null, "learning-record"),
          label = element("label"),
          check = element("input");
        check.type = "checkbox";
        check.checked = approvals.has(name);
        check.disabled = !writable;
        check.onchange = () => {
          if (check.checked) approvals.add(name);
          else {
            approvals.delete(name);
            withdrawQueuedApproval();
          }
          enable();
        };
        label.append(check, document.createTextNode(" Approve " + name));
        row.append(label, element("pre", raw));
        exact.append(row);
      }
      enable();
      exact.append(add);
      publicBox.append(exact);
    }
    form.onsubmit = async (event) => {
      event.preventDefault();
      const seq = ++generation;
      withdrawQueuedApproval();
      model.preview = null;
      model.approved = new Set();
      publicBox.replaceChildren();
      preview.disabled = true;
      message.textContent = "Preparing preview…";
      try {
        reviewFields(editor.value);
        const result = await api("publication_preview", {
          scope,
          request_json: reviewRequest(origin, ordinal, editor.value),
        });
        if (!live() || seq !== generation) return;
        if (
          result.knowledge_id !== route.id ||
          result.expected_revision_text !== ordinal ||
          typeof result.source_snapshot !== "string" ||
          typeof result.public_fields_json !== "string"
        ) {
          throw new Error(
            "The public preview does not match the selected revision.",
          );
        }
        reviewFields(result.public_fields_json);
        await bindAfterRead();
        if (!live() || seq !== generation) return;
        model.preview = result;
        display();
        message.textContent = "Preview ready. Review each public field.";
      } catch (err) {
        if (live() && seq === generation) message.textContent = err.message;
      } finally {
        if (live() && seq === generation) {
          preview.disabled = false;
          message.focus();
        }
      }
    };
    display();
  }

  function queue(body, { open, live }) {
    const rows = element("div"),
      note = reviewMessage(),
      submit = action(
        "Submit selected reviews",
        () =>
          send([...entries.values()].filter((e) => e.selected && !e.complete)),
      );
    body.append(
      facts([["Destination project", scope], ["Review session", sessionID]]),
      rows,
      submit,
      note,
    );

    function draw() {
      if (!live()) return;
      rows.replaceChildren();
      for (const [slot, entry] of entries) {
        const row = element("article", null, "learning-record"),
          label = element("label"),
          check = element("input");
        check.type = "checkbox";
        check.checked = entry.selected;
        check.disabled = sending || entry.complete || !writable;
        check.onchange = () => {
          entry.selected = check.checked;
          controls();
        };
        label.append(check, document.createTextNode(" " + entry.label));
        row.append(label, element("p", entry.state));
        const detail = element("details");
        detail.append(
          element("summary", "Exact queued request"),
          element("pre", entry.item.request_json),
        );
        row.append(detail);
        if (!entry.complete) {
          if (entry.failure) {
            const retry = action("Retry exact request", () => send([entry]));
            retry.disabled = sending || !writable;
            row.append(retry);
          }
          if (entry.replaceable) {
            const edit = action(
              entry.failure ? "Refresh review" : "Edit review",
              () => {
                if (
                  entry.route.name === "Preview publication" && entry.failure
                ) {
                  const d = draft(slot);
                  d.preview = null;
                  d.approved = new Set();
                }
                open({ ...entry.route, refresh: !!entry.failure });
              },
            );
            edit.disabled = sending;
            row.append(edit);
          }
          const remove = action("Remove from queue", () => {
            entries.delete(slot);
            draw();
            note.textContent = "Removed from this queue.";
            note.focus();
          });
          remove.disabled = sending || !entry.replaceable;
          row.append(remove);
        }
        rows.append(row);
      }
      if (!entries.size) {
        rows.append(element("p", "No reviews queued.", "empty"));
      }
      controls();
    }
    function controls() {
      submit.disabled = !writable || sending ||
        ![...entries.values()].some((e) => e.selected && !e.complete);
    }
    async function send(selected) {
      if (!writable || sending || !selected.length) return;
      const batch = {
        scope,
        session_id: sessionID,
        database_id: databaseID,
        items: selected.map((e) => e.item),
      };
      if (
        selected.length > 16 ||
        new TextEncoder().encode(JSON.stringify(batch)).byteLength > 1024 * 1024
      ) {
        note.textContent =
          "Select a smaller batch (up to 16 items and 1 MiB). The queue retains every item.";
        note.focus();
        return;
      }
      sending = true;
      draw();
      note.textContent = "Submitting " + selected.length + " review(s)…";
      for (const entry of selected) entry.replaceable = false;
      try {
        const result = await api("review_batch", batch);
        for (const entry of selected) {
          const matches = result.items?.filter((r) => r.id === entry.item.id) ||
            [];
          const outcome = matches.length === 1 && matches[0];
          if (outcome.result?.id && !outcome.error) {
            entry.complete = true;
            entry.failure = false;
            entry.selected = false;
            entry.state =
              (outcome.result.replayed ? "Replayed · " : "Recorded · ") +
              outcome.result.id;
          } else {
            entry.failure = true;
            entry.replaceable = refused.has(outcome.error?.code);
            const detail = outcome.error?.code
              ? outcome.error.code + " · " + outcome.error.message
              : "Retry the exact request.";
            entry.state = entry.replaceable
              ? detail
              : "Acknowledgement unavailable · " + detail;
          }
        }
      } catch (err) {
        for (const entry of selected) {
          entry.failure = true;
          entry.state = "Acknowledgement unavailable · " + err.message;
        }
      } finally {
        sending = false;
        updateQueue?.();
        if (live()) {
          const complete = selected.filter((e) => e.complete).length;
          note.textContent = complete + " recorded or replayed; " +
            (selected.length - complete) + " require attention.";
          note.focus();
        }
      }
    }
    updateQueue = draw;
    draw();
  }
  return { candidate, publication, queue };
}

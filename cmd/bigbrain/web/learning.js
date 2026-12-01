function learningContext(context, origins) {
  const rows = Object.entries(context).map(([name, value]) => {
    const origin = origins[name];
    return [
      name,
      [JSON.stringify(value), origin?.origin, origin?.source].filter(Boolean)
        .join(" · "),
    ];
  });
  return rows.length
    ? facts(rows)
    : element("p", "No task facts supplied.", "empty");
}

function learningCondition(c) {
  if (!c || !Object.keys(c).length) return "Not recorded";
  if (c.all || c.any) {
    return "(" +
      (c.all || c.any).map(learningCondition).join(c.all ? " AND " : " OR ") +
      ")";
  }
  if (c.not) return "NOT (" + learningCondition(c.not) + ")";
  return [c.field, c.op, JSON.stringify(c.value), c.scheme].filter(Boolean)
    .join(" ");
}

function learningTime(value) {
  return typeof value === "string" && !value.startsWith("0001-01-01") &&
      Number.isFinite(Date.parse(value))
    ? timeLabel(value)
    : null;
}

function emittedReceipt(receipt) {
  const box = section("Emitted recall receipt");
  box.append(facts([
    ["Emitted", timeLabel(receipt.at)],
    ["UTF-8 bytes", receipt.bytes + " / " + receipt.limit],
    ["Content hash", receipt.hash],
    ["Duplicates", receipt.duplicates],
    ["Omitted for budget", receipt.budget_skipped],
    ["Retrieval fallback", receipt.fallback || "None reported"],
  ]));
  for (const memory of receipt.memories || []) {
    box.append(
      facts([["Memory", memory.id], ["Content hash", memory.hash], [
        "Retrieval reason",
        memory.reason,
      ]]),
    );
  }
  return box;
}

async function mountLearning(
  page,
  api,
  selection,
  current,
  openActivity,
  reviews,
) {
  const scope = selection.scope, trail = [{ name: "Experiences" }];
  let generation = 0;

  function open(route, replace = false) {
    trail.at(-1).focus = document.activeElement?.textContent;
    if (replace) trail.pop();
    trail.push(route);
    return render(false, true);
  }
  function revisionLink(id, ordinal, knowledgeScope) {
    const owner = knowledgeScope || scope;
    const button = action(
      "Inspect revision " + ordinal + " · " + id,
      () => open({ name: "Knowledge revision", id, ordinal, owner }),
      "text-button",
    );
    if (typeof ordinal === "number" && !Number.isSafeInteger(ordinal)) {
      button.disabled = true;
      button.textContent = "Exact revision number unavailable · " + id;
    } else if (owner === "global" && !selection.include_global) {
      button.disabled = true;
      button.textContent += " · Enable Include global to inspect";
    }
    return button;
  }
  function evidence(box, ids, label = "Evidence", statuses) {
    if (!ids?.length) return;
    const group = element("div", null, "learning-links");
    group.append(element("strong", label));
    for (const id of ids) {
      group.append(
        action(
          id + (statuses ? " · " + (statuses[id] || "uninspected") : ""),
          () => open({ name: "Evidence", id }),
          "text-button",
        ),
      );
    }
    box.append(group);
  }
  function assessment(o) {
    const box = element("article", null, "learning-record");
    box.append(
      element("h3", displayType(o.target_kind) + " result · " + o.result),
    );
    box.append(facts([
      ["Assessment", o.id],
      ["Target", o.target_id],
      ["Execution", o.execution_id],
      ["Result", o.result],
      [
        "Independent verification",
        o.independently_verified ? "Verified" : "Unverified",
      ],
      ["Verification kind", o.verification.kind],
      ["Verifier", o.verification.assessor],
      ["Observed check", o.verification.check_description],
      ["Observed", timeLabel(o.observed_at)],
      ["Assessment status", o.effective ? "Effective" : "Superseded"],
    ]));
    if (o.supersedes_assessment_id) {
      box.append(facts([["Corrects assessment", o.supersedes_assessment_id]]));
    }
    evidence(box, o.verification.evidence_ids, "Verification evidence");
    if (o.target_kind === "application") {
      box.append(
        facts([
          ["Recorded utility", o.utility],
          ["Effective utility", o.effective_utility || "unknown"],
          ["Utility assessor", o.utility_assessor],
          ["Utility rationale", o.utility_rationale],
        ]),
      );
      evidence(box, o.utility_evidence_ids, "Utility evidence");
    }
    return box;
  }
  function timeline(data, box) {
    const e = data.experience;
    box.append(
      element("h2", e.goal),
      facts([
        ["Task", e.task_id],
        ["Experience", e.id],
        ["Scope", e.scope],
        ["Started", timeLabel(e.started_at)],
        ["Agent", e.producer.agent],
        ["Model", e.producer.model],
        ["Producer source", e.producer.source],
        ["Prompt version", e.producer.prompt_version],
      ]),
    );
    if (e.host_session_id) {
      box.append(
        action(
          "Activity for session " + e.host_session_id,
          () => openActivity(e.host_session_id),
          "text-button",
        ),
      );
    }
    const context = section("Recorded task context");
    context.append(learningContext(e.context, e.context_origins));
    box.append(
      context,
      action(
        "Preview briefing for this experience",
        () => open({ name: "Briefing preview", experience: e }),
      ),
    );
    evidence(box, e.evidence_ids, "Task evidence");

    const attempts = section("Attempt timeline"),
      assessments = new Set(),
      applications = new Set();
    function addApplication(event, parent) {
      if (applications.has(event.application_id)) return;
      applications.add(event.application_id);
      const events = data.applications.filter((other) =>
        other.application_id === event.application_id
      );
      parent.append(
        action(
          "Application " + event.application_id + " · " +
            events.map((item) => item.state).join(" → "),
          () =>
            open({
              name: "Stored application receipt",
              id: event.application_id,
              experienceID: e.id,
            }),
          "text-button",
        ),
      );
    }
    for (const [index, attempt] of data.attempts.entries()) {
      const row = element("article", null, "learning-record");
      row.append(
        element("h3", "Attempt " + (index + 1)),
        element("p", attempt.approach),
        facts([["Attempt ID", attempt.id], [
          "Previous attempt",
          attempt.previous_attempt_id,
        ]]),
      );
      evidence(row, attempt.evidence_ids);
      for (
        const event of data.applications.filter((event) =>
          event.attempt_id === attempt.id
        )
      ) addApplication(event, row);
      for (
        const o of data.assessments.filter((o) =>
          o.target_kind === "attempt" && o.target_id === attempt.id
        )
      ) {
        assessments.add(o.id);
        row.append(assessment(o));
      }
      attempts.append(row);
    }
    if (!data.attempts.length) {
      attempts.append(element("p", "No attempts returned.", "empty"));
    }
    box.append(attempts);
    for (const event of data.applications) addApplication(event, attempts);
    const results = section("Assessments");
    for (const o of data.assessments.filter((o) => !assessments.has(o.id))) {
      results.append(assessment(o));
    }
    if (!data.assessments.length) {
      results.append(element(
        "p",
        data.truncated
          ? "No assessment in the returned portion of this timeline."
          : "No recorded result. The outcome is unknown.",
        "empty",
      ));
    }
    if (results.children.length > 1) box.append(results);
    const candidates = section("Learning candidates");
    for (const c of data.candidates) {
      const row = element("article", null, "learning-record");
      row.append(
        element("h3", c.status + " · " + c.statement),
        action(
          "Inspect candidate " + c.id,
          () => open({ name: "Candidate evidence", id: c.id }),
          "text-button",
        ),
      );
      row.append(
        action(
          "Review candidate",
          () => open({ name: "Candidate review", id: c.id }),
        ),
      );
      if (c.knowledge_id && c.revision) {
        row.append(revisionLink(c.knowledge_id, c.revision));
      }
      candidates.append(row);
    }
    if (!data.candidates.length) {
      candidates.append(
        element("p", "No linked candidates returned.", "empty"),
      );
    }
    box.append(candidates);
    if (data.truncated || data.candidates_truncated) {
      box.append(
        element(
          "p",
          [
            data.truncated && "Experience history",
            data.candidates_truncated && "Candidate list",
          ].filter(Boolean).join(" and ") + " truncated by the read limit.",
        ),
      );
    }
  }
  async function render(restore = false, focus = false) {
    const seq = ++generation, live = () => current() && generation === seq;
    const route = trail.at(-1), body = element("div", null, "learning-view");
    const title = heading(route.name, scope);
    title.firstElementChild.tabIndex = -1;
    page.replaceChildren();
    if (trail.length > 1) {
      page.append(action("Back to " + trail.at(-2).name, () => {
        trail.pop();
        return render(true, true);
      }, "text-button"));
    }
    page.append(title);
    if (route.name !== "Review queue") {
      page.append(
        action(
          "Review queue",
          () => open({ name: "Review queue" }),
          "text-button",
        ),
      );
    }
    page.append(body);
    body.setAttribute("aria-busy", "true");
    const loading = element("p", "Loading…");
    loading.setAttribute("role", "status");
    body.append(loading);
    try {
      if (route.name === "Experiences") {
        const list = section(
          "Recorded experiences",
          action("Prepare briefing", () => open({ name: "Briefing preview" })),
        );
        if (!route.batch) {
          const batch = await api("experiences", { scope, limit: 10 });
          if (!live()) return;
          route.batch = batch;
        }
        body.append(list);
        function showRows() {
          list.querySelector(".rows")?.remove();
          const rows = element("div", null, "rows");
          list.append(rows);
          for (const e of route.batch.experiences) {
            const b = action(
              "",
              () => open({ name: "Experience timeline", id: e.id }),
              "memory-row",
            );
            const copy = element("span", null, "row-copy");
            copy.append(
              element("strong", e.goal),
              element(
                "small",
                [e.task_id, timeLabel(e.started_at), e.id].join(" · "),
              ),
            );
            b.append(copy, icon("next"));
            rows.append(b);
          }
          if (!route.batch.experiences.length) {
            rows.append(
              element("p", "No recorded experiences in this project.", "empty"),
            );
          }
          if (route.batch.next_cursor) {
            const more = action("Load more experiences", async () => {
              more.disabled = true;
              try {
                const next = await api("experiences", {
                  scope,
                  limit: 10,
                  cursor: route.batch.next_cursor,
                });
                if (!live()) return;
                const firstAdded = route.batch.experiences.length;
                route.batch.experiences.push(...next.experiences);
                route.batch.next_cursor = next.next_cursor;
                showRows();
                list.querySelectorAll(".memory-row")[firstAdded]?.focus();
              } catch (err) {
                if (live()) rows.append(element("p", err.message));
              } finally {
                more.disabled = false;
              }
            });
            rows.append(more);
          }
        }
        showRows();
      } else if (route.name === "Experience timeline") {
        const data = await api("experience", { scope, id: route.id });
        if (!live()) return;
        timeline(data, body);
      } else if (route.name === "Stored application receipt") {
        const [receipt, episode] = await Promise.allSettled([
          api("application", { scope, application_id: route.id, event_id: "" }),
          api("experience", { scope, id: route.experienceID }),
        ]);
        if (!live()) return;
        if (receipt.status === "rejected") throw receipt.reason;
        body.append(facts([["Application ID", route.id]]));
        for (const e of receipt.value.events) {
          const record = section("Application state · " + e.state);
          record.append(
            facts([
              ["Event", e.id],
              ["Event status", e.current ? "Current" : "Historical"],
              ["Recorded", timeLabel(e.recorded_at)],
              ["Reason", e.transition_reason],
              ["Deviation", e.deviation],
              ["Experience", e.experience_id],
              ["Attempt", e.attempt_id],
              ["Previous event", e.previous_event_id],
              ["Stored context fingerprint", e.context_fingerprint],
              ["Knowledge scope", e.knowledge_scope || e.scope],
              ["Knowledge ID", e.knowledge_id],
              ["Exact revision", e.knowledge_revision],
            ]),
            revisionLink(
              e.knowledge_id,
              e.knowledge_revision,
              e.knowledge_scope,
            ),
          );
          body.append(record);
        }
        if (episode.status === "fulfilled") {
          const outcomes = episode.value.assessments.filter((o) =>
            o.target_kind === "application" && o.target_id === route.id
          );
          for (const o of outcomes) body.append(assessment(o));
          if (episode.value.truncated) {
            body.append(
              element(
                "p",
                "The experience read was truncated. Further assessments may exist.",
              ),
            );
          } else if (!outcomes.length) {
            body.append(
              element(
                "p",
                "No application assessment recorded. Result and utility are unknown.",
                "empty",
              ),
            );
          }
        } else {
          body.append(
            element("p", "Assessments unavailable. " + episode.reason.message),
            action("Retry assessments", () => render(false, true)),
          );
        }
      } else if (route.name === "Briefing preview") {
        mountBriefing(body, api, selection, route, live, revisionLink);
      } else if (route.name === "Candidate review") {
        await reviews.candidate(body, route, {
          open,
          live,
          evidence,
          revisionLink,
        });
      } else if (route.name === "Review queue") {
        reviews.queue(body, { open, live });
      } else if (route.name === "Preview publication") {
        reviews.publication(body, route, { open, live });
      } else if (route.name === "Compare revisions") {
        compareRevisions(body, api, selection, route, live);
      } else if (route.name === "Knowledge revision") {
        const data = await api(
          "revision",
          typeof route.ordinal === "string"
            ? reviewRevisionRequest(
              selection,
              route.id,
              route.owner,
              route.ordinal,
            )
            : {
              scope,
              knowledge_scope: route.owner,
              knowledge_id: route.id,
              revision: route.ordinal,
              include_global: route.owner === "global" &&
                selection.include_global,
            },
        );
        if (!live()) return;
        const r = data.revision;
        if (
          r.knowledge_id !== route.id ||
          (data.revision_json
              ? revisionFields(data.revision_json).get("revision")
              : reviewOrdinal(r.revision)) !== reviewOrdinal(route.ordinal) ||
          r.scope !== route.owner
        ) {
          throw new Error(
            "The returned revision does not match the requested scope, family and ordinal.",
          );
        }
        body.append(
          element("h2", r.statement || "Statement unavailable"),
          facts([
            ["Knowledge ID", r.knowledge_id],
            ["Revision", route.ordinal],
            ["Scope", r.scope],
            ["Kind", r.knowledge_kind || null],
            ["Lifecycle", r.lifecycle || null],
            ["Support", data.support_status || "unknown"],
            ["Approved source", r.approved_source || null],
            ["Applies when", learningCondition(r.applies_when)],
            [
              "Exclusions",
              Array.isArray(r.excluded_when)
                ? r.excluded_when.map(learningCondition).join("\n") || "None"
                : null,
            ],
            ["Verification recipe", r.verification_recipe?.join("\n") || null],
            ["Reviewer", r.review?.reviewer || null],
            ["Policy", r.review?.policy_version || null],
            ["Reviewed", learningTime(r.review?.reviewed_at)],
          ]),
        );
        body.append(
          action(
            "Compare revisions",
            () => open({ ...route, name: "Compare revisions" }),
          ),
        );
        if (r.scope === scope) {
          body.append(
            action(
              "Preview publication",
              () =>
                open({
                  ...route,
                  name: "Preview publication",
                  privateRead: data,
                }),
            ),
          );
        }
        if (r.procedure) {
          body.append(element("pre", JSON.stringify(r.procedure, null, 2)));
        }
      } else if (route.name === "Evidence") {
        const data = await api("evidence", { scope, id: route.id });
        if (!live()) return;
        body.append(
          element("h2", data.text),
          facts([
            ["Evidence ID", data.id],
            ["Status", data.status],
            ["Source", data.source],
            ["Origin", data.origin],
            ["Observed", learningTime(data.observed_at)],
            ["Artifact status", data.artifact_status],
          ]),
        );
        if (data.check_receipt) {
          body.append(
            facts([["Execution", data.check_receipt.execution_id], [
              "Check",
              data.check_receipt.check_description,
            ], ["Artifact reference", data.check_receipt.artifact_ref]]),
          );
        }
        if (data.invalidation) {
          body.append(
            facts([["Invalidation reason", data.invalidation.reason], [
              "Invalidation source",
              data.invalidation.source,
            ], ["Invalidated", timeLabel(data.invalidation.at)]]),
          );
        }
      } else {
        const data = await api("history", {
          scope,
          include_global: false,
          id: route.id,
          limit: 5,
        });
        if (!live()) return;
        body.append(
          element("h2", data.memory.text),
          facts([
            ["ID", data.memory.id],
            ["Status", data.status],
            ["Source", data.memory.source],
            ["Scope", data.memory.scope],
            ["Recorded", timeLabel(data.memory.recorded_at)],
          ]),
        );
        if (data.invalidation) {
          body.append(
            facts([["Invalidation reason", data.invalidation.reason], [
              "Invalidation source",
              data.invalidation.source,
            ]]),
          );
        }
        if (data.candidate) {
          const c = data.candidate;
          body.append(
            facts([
              ["Candidate status", c.status],
              ["Lifecycle", c.lifecycle],
              ["Rationale", c.rationale],
              ["Source snapshot", c.source_snapshot],
              ["Proposed condition", learningCondition(c.applies_when)],
              [
                "Exclusions",
                Array.isArray(c.excluded_when)
                  ? c.excluded_when.map(learningCondition).join("\n") || "None"
                  : null,
              ],
            ]),
          );
          for (
            const [name, ids, count] of [[
              "Supporting",
              c.supporting_evidence_ids,
              c.required_support_count,
            ], ["Contrary", c.contrary_evidence_ids, c.required_contrary_count]]
          ) {
            evidence(body, ids, name + " evidence");
            const remaining = ids?.length || 0;
            if (count > remaining) {
              body.append(
                element(
                  "p",
                  (count - remaining) + " " + name.toLowerCase() +
                    " evidence reference(s) no longer available.",
                ),
              );
            }
          }
        }
      }
      if (live() && focus) {
        const previous = restore &&
          [...body.querySelectorAll("button")].find((b) =>
            b.textContent === route.focus
          );
        (previous || title.firstElementChild).focus();
      }
    } catch (e) {
      if (live()) {
        const message = element("p", route.name + " unavailable. " + e.message);
        message.setAttribute("role", "status");
        body.replaceChildren(
          message,
          action("Try again", () => render(false, true)),
        );
      }
    } finally {
      if (live()) {
        loading.remove();
        body.removeAttribute("aria-busy");
      }
    }
  }
  await render();
}

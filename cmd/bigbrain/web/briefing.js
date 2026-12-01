function mountBriefing(box, api, selection, route, live, revisionLink) {
  const form = element("form", null, "briefing-form"), output = element("div");
  const message = element("p");
  message.setAttribute("role", "status");
  let sequence = 0;
  function field(parent, caption, control) {
    const label = element("label");
    label.append(element("span", caption), control);
    parent.append(label);
    return control;
  }
  function number(parent, caption, value, max) {
    const control = field(parent, caption, element("input"));
    control.type = "number";
    control.min = "1";
    control.max = String(max);
    control.required = true;
    control.value = value;
    return control;
  }

  const e = route.experience, prior = route.request;
  let custom;
  if (e) {
    form.append(
      element("h2", e.goal),
      facts([["Task", e.task_id], ["Experience", e.id], [
        "Context source",
        "Saved experience",
      ]]),
      learningContext(e.context, e.context_origins),
    );
  } else {
    const id = field(form, "Task ID", element("input"));
    const goal = field(form, "Task goal", element("textarea"));
    id.required = goal.required = true;
    id.value = prior?.task_id || "";
    goal.value = prior?.goal || "";
    const factRows = element("div", null, "fact-rows");
    const add = action("Add task fact", () => {
      changed();
      addRow().focus();
    }, "text-button");
    form.append(element("h3", "Observed task facts"), factRows, add);
    const choices = [
      "language",
      "target.os",
      "target.arch",
      "build.linkage",
      "deployment.mode",
      "native_library.available",
      "library.name",
      "library.version",
      "runtime.version",
    ];
    function select(options) {
      const control = element("select");
      for (const value of options) control.add(new Option(value, value));
      return control;
    }
    const inputs = new Map();
    function addRow(name = "", value = "", provenance = {}) {
      const row = element("fieldset", null, "fact-inputs");
      row.append(element("legend", "Task fact"));
      const key = field(row, "Field", select(choices));
      key.value = name || choices.find((choice) =>
        ![...inputs.values()].some((input) =>
          input.key.value === choice
        )
      ) || choices[0];
      const val = field(row, "Value", element("input"));
      val.required = true;
      val.value = String(value);
      const origin = field(
        row,
        "Origin",
        select(["user_statement", "tool_result", "agent_summary"]),
      );
      origin.value = provenance.origin || "user_statement";
      const source = field(row, "Source", element("input"));
      source.required = true;
      source.value = provenance.source || "";
      row.append(action("Remove fact", () => {
        inputs.delete(row);
        row.remove();
        changed();
        add.focus();
      }, "text-button"));
      inputs.set(row, { key, val, origin, source });
      factRows.append(row);
      return key;
    }
    for (const [key, val] of Object.entries(prior?.context || {})) {
      addRow(key, val, prior.context_origins[key]);
    }
    custom = () => {
      const context = {}, context_origins = {};
      for (const { key, val, origin, source } of inputs.values()) {
        if (Object.hasOwn(context, key.value)) {
          throw new Error("Each task fact needs a unique field.");
        }
        let value = val.value;
        if (key.value === "native_library.available") {
          if (!["true", "false"].includes(value)) {
            throw new Error("Use true or false for native_library.available.");
          }
          value = value === "true";
        }
        context[key.value] = value;
        context_origins[key.value] = {
          origin: origin.value,
          source: source.value,
        };
      }
      return { task_id: id.value, goal: goal.value, context, context_origins };
    };
  }
  const controls = element("div", null, "briefing-limits");
  const bytes = number(
    controls,
    "UTF-8 byte budget",
    prior?.max_content_bytes ?? 8192,
    8192,
  );
  const limit = number(controls, "Maximum items", prior?.max_items ?? 5, 5);
  const submit = element("button", "Generate preview", "primary");
  submit.type = "submit";
  form.append(controls, submit, message);
  box.append(form, output);
  function changed() {
    sequence++;
    submit.disabled = false;
    route.packet = undefined;
    message.textContent = "";
    output.replaceChildren();
  }
  form.addEventListener("input", changed);
  form.onsubmit = async (event) => {
    event.preventDefault();
    const seq = ++sequence;
    submit.disabled = true;
    route.packet = undefined;
    output.replaceChildren();
    message.textContent = "Preparing briefing…";
    try {
      const request = {
        ...selection,
        max_content_bytes: bytes.valueAsNumber,
        max_items: limit.valueAsNumber,
        ...(e ? { experience_id: e.id } : custom()),
      };
      const packet = await api("briefing", request);
      if (!live() || seq !== sequence) return;
      route.request = request;
      route.packet = packet;
      display(packet, request);
      message.textContent = "Preview generated.";
    } catch (err) {
      if (live() && seq === sequence) message.textContent = err.message;
    } finally {
      if (live() && seq === sequence) submit.disabled = false;
    }
  };
  function display(packet, request) {
    const result = section("Fresh briefing preview");
    result.append(
      facts([
        ["Coverage", packet.coverage_state],
        [
          "UTF-8 bytes",
          packet.content_bytes + " / " + request.max_content_bytes,
        ],
        ["Omitted items", packet.omitted_items],
        ["Maximum items", request.max_items],
        ["Scope", request.scope],
        ["Include global", request.include_global ? "Yes" : "No"],
        ["Context fingerprint", packet.context_fingerprint],
        ["Packet reasons", packet.reasons.join(" · ") || "None"],
      ]),
    );
    const explanations = {
      RETRIEVAL_FALLBACK:
        "Semantic retrieval was unavailable. The engine checked text matches and eligible supporting observations.",
      BUDGET_EXCLUDED:
        "Whole advice items were omitted to fit the requested budget.",
      CANDIDATE_BUDGET_EXHAUSTED:
        "The inspection limit was reached before all candidates could be evaluated.",
    };
    for (const code of packet.reasons) {
      if (explanations[code]) result.append(element("p", explanations[code]));
    }
    for (const item of packet.items) {
      const row = element("article", null, "learning-record");
      row.append(element("h3", item.disposition + " · " + item.knowledge_kind));
      if (item.statement) row.append(element("p", item.statement));
      const metadata = [
        ["Scope", item.scope],
        ["Knowledge ID", item.knowledge_id],
        ["Revision", item.revision],
        ["Reasons", item.reasons.join(" · ") || "None"],
      ];
      if (item.approved_source) {
        metadata.push(["Approved source", item.approved_source]);
      }
      if (item.applies_when) {
        metadata.push(["Applies when", learningCondition(item.applies_when)]);
      }
      if (item.excluded_when) {
        metadata.push([
          "Exclusions",
          item.excluded_when.map(learningCondition).join("\n") || "None",
        ]);
      }
      if (item.missing_fields?.length) {
        metadata.push(["Missing facts", item.missing_fields.join(", ")]);
      }
      if (item.next_check) metadata.push(["Next check", item.next_check]);
      if (item.conflict_ids?.length) {
        metadata.push(["Conflict IDs", item.conflict_ids.join(", ")]);
      }
      row.append(
        facts(metadata),
        revisionLink(item.knowledge_id, item.revision, item.scope),
      );
      result.append(row);
    }
    const exact = element("details");
    exact.append(
      element("summary", "Exact briefing content"),
      element("pre", packet.content),
    );
    result.append(exact);
    output.replaceChildren(result);
  }
  if (route.packet) display(route.packet, route.request);
}

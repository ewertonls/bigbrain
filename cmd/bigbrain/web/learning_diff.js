// Read top-level JSON fields without routing a signed 64-bit integer through
// JavaScript's Number. Values stay in their original JSON representation.
function reviewFields(raw) {
  const value = JSON.parse(raw);
  if (!value || typeof value !== "object" || Array.isArray(value)) {
    throw new Error("Expected a JSON object.");
  }
  const fields = new Map();
  let start = 1, depth = 0, name, quoted = false, escaped = false;
  raw = raw.trim();
  for (let i = 1; i < raw.length; i++) {
    const c = raw[i];
    if (quoted) {
      if (escaped) escaped = false;
      else if (c === "\\") escaped = true;
      else if (c === '"') quoted = false;
    } else if (c === '"') quoted = true;
    else if (c === ":" && !depth && name === undefined) {
      name = JSON.parse(raw.slice(start, i));
      start = i + 1;
    } else if (!depth && (c === "," || c === "}")) {
      if (name !== undefined) {
        if (fields.has(name)) throw new Error("Repeated JSON field: " + name);
        fields.set(name, raw.slice(start, i).trim());
      }
      name = undefined;
      start = i + 1;
    } else if (c === "{" || c === "[") depth++;
    else if (c === "}" || c === "]") depth--;
  }
  return fields;
}

function reviewValue(raw) {
  if (raw === undefined || raw === "null") return "Not recorded";
  const value = JSON.parse(raw);
  if (typeof value === "string") return value;
  if (Array.isArray(value) && value.every((item) => typeof item === "string")) {
    return value.join("\n") || "None";
  }
  if (typeof value === "object") {
    let safe = true;
    JSON.parse(raw, (_key, v) => {
      if (typeof v === "number" && !Number.isSafeInteger(v)) safe = false;
      return v;
    });
    if (safe) return JSON.stringify(value, null, 2);
  }
  return raw;
}

const reviewColumns = [
  ["Kind", "knowledge_kind"],
  ["Statement", "statement"],
  ["Applies when", "applies_when"],
  ["Exclusions", "excluded_when"],
  ["Procedure steps, parameters and exit checks", "procedure"],
  ["Verification recipe", "verification_recipe"],
  ["Limitations", "limitations"],
  ["Supporting evidence", "supporting_evidence_ids"],
  ["Contrary evidence", "contrary_evidence_ids"],
  ["Rationale", "rationale"],
  ["Source", "approved_source"],
];

function reviewDiff(left, right, leftLabel, rightLabel) {
  const group = section("Changes");
  for (const [label, key] of reviewColumns) {
    const a = left.get(key), b = right.get(key);
    if (a === undefined && b === undefined) continue;
    const field = element("article", null, "learning-record");
    const title = element("h3", label);
    if (a !== undefined && b !== undefined && a !== b) {
      title.append(element("small", "Changed", "change-label"));
    }
    const values = element("div", null, "review-comparison");
    for (const [side, raw] of [[leftLabel, a], [rightLabel, b]]) {
      const column = element("div");
      column.append(element("strong", side), element("pre", reviewValue(raw)));
      values.append(column);
    }
    field.append(title, values);
    group.append(field);
  }
  return group;
}

function revisionFields(raw) {
  const result = reviewFields(raw);
  const fields = reviewFields(result.get("revision"));
  if (result.get("review") && result.get("review") !== "null") {
    const rationale = reviewFields(result.get("review")).get("rationale");
    if (rationale) fields.set("rationale", rationale);
  }
  return fields;
}

function reviewOrdinal(value) {
  if (typeof value === "number" && !Number.isSafeInteger(value)) {
    throw new Error("This response omitted the exact revision number.");
  }
  if (!/^[1-9][0-9]*$/.test(String(value))) {
    throw new Error("Enter a positive revision number.");
  }
  return String(value);
}

function reviewRevisionRequest(selection, id, owner, ordinal) {
  return {
    scope: selection.scope,
    knowledge_scope: owner,
    knowledge_id: id,
    revision_text: reviewOrdinal(ordinal),
    include_global: owner === "global" && selection.include_global,
  };
}

function compareRevisions(body, api, selection, route, live) {
  const form = element("form", null, "briefing-form"),
    label = element("label", "Compare with revision"),
    input = element("input"),
    submit = element("button", "Compare"),
    output = element("div");
  input.required = true;
  input.inputMode = "numeric";
  input.value = route.compareWith || "";
  input.oninput = () => {
    route.compareWith = input.value;
  };
  label.append(input);
  form.append(label, submit);
  body.append(
    facts([["Knowledge ID", route.id], ["Scope", route.owner], [
      "Selected revision",
      route.ordinal,
    ]]),
    form,
    output,
  );
  form.onsubmit = async (event) => {
    event.preventDefault();
    submit.disabled = true;
    output.replaceChildren();
    try {
      const other = reviewOrdinal(input.value);
      const revisions = await Promise.all(
        [route.ordinal, other].map((ordinal) =>
          api(
            "revision",
            reviewRevisionRequest(selection, route.id, route.owner, ordinal),
          )
        ),
      );
      if (!live()) return;
      const fields = revisions.map((r, i) => {
        const raw = revisionFields(r.revision_json);
        if (
          JSON.parse(raw.get("knowledge_id")) !== route.id ||
          JSON.parse(raw.get("scope")) !== route.owner ||
          raw.get("revision") !== String([route.ordinal, other][i])
        ) {
          throw new Error(
            "The returned revision does not match this comparison.",
          );
        }
        return raw;
      });
      output.append(
        reviewDiff(
          fields[0],
          fields[1],
          "Revision " + route.ordinal,
          "Revision " + other,
        ),
      );
    } catch (err) {
      if (live()) output.textContent = err.message;
    } finally {
      if (live()) {
        submit.disabled = false;
        output.tabIndex = -1;
        output.focus();
      }
    }
  };
}

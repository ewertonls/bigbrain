// Run with Node.js, Ajv 8 and ajv-formats. These are spike-only dependencies.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const Ajv2020 = require("ajv/dist/2020");
const addFormats = require("ajv-formats");

function read(file) {
  return JSON.parse(fs.readFileSync(path.join(__dirname, file), "utf8"));
}

const ajv = new Ajv2020({ allErrors: true, strictTypes: false });
addFormats(ajv);
const validate = ajv.compile(read("schemas/learning-contract.schema.json"));
const validateProcedure = ajv.compile(read("schemas/procedure.schema.json"));
const validatePreference = ajv.compile(read("schemas/preference-declaration.schema.json"));

function accept(record) {
  assert.ok(validate(record), ajv.errorsText(validate.errors, { separator: "\n" }));
}

function rejectAt(record, field, keyword) {
  assert.equal(validate(record), false, `expected rejection at ${field}`);
  assert.ok(
    validate.errors.some(e => e.instancePath === field && e.keyword === keyword),
    `expected ${keyword} at ${field}: ${ajv.errorsText(validate.errors)}`
  );
}

const origin = read("examples/relocatable-package.json");
const request = read("examples/target-task.json");
const target = read("examples/application-result.json");
for (const record of [...origin, request, ...target]) accept(record);

const preference = read("examples/preference-declaration.json");
assert.ok(validatePreference(preference), ajv.errorsText(validatePreference.errors));
assert.ok(validatePreference({ ...preference, preference_id: "preference-1", expected_revision: 1 }));
assert.equal(validatePreference({ ...preference, preference_id: "preference-1" }), false);
assert.equal(validatePreference({ ...preference, expected_revision: 1 }), false);
assert.equal(validatePreference({ ...preference, origin: "agent_summary" }), false);
assert.equal(validatePreference({ ...preference, excluded_when: null }), false);

const constraints = {
  N01: ["/verification/evidence_ids", "minItems"],
  N02: ["/knowledge_revision", "minimum"],
  N03: ["/applies_when/all", "minItems"],
  N04: ["/result", "enum"],
  N05: ["/utility", "const"],
};
const { cases } = read("examples/invalid-examples.json");
assert.deepEqual(cases.map(c => c.id).sort(), Object.keys(constraints));
for (const { id, record } of cases) rejectAt(record, ...constraints[id]);

const experience = origin.find(r => r.kind === "experience");
rejectAt({ ...experience, started_at: "yesterday" }, "/started_at", "format");

const application = target.find(r => r.kind === "application");
accept({ ...application, knowledge_scope: "global" });
rejectAt({ ...application, knowledge_scope: "project:other" }, "/knowledge_scope", "const");

const revision = target.find(r => r.kind === "knowledge_revision");
const restored = { ...revision, scope: "project:trial", revision: 3, revert_revision: 1 };
accept(restored);
rejectAt({ ...restored, revert_revision: 0 }, "/revert_revision", "minimum");
rejectAt({ ...restored, scope: "global" }, "/scope", "pattern");

// The store spike resolves these fixture aliases to real memory IDs and
// exercises the scope check. Both records are structurally valid in isolation.
const proposal = origin.find(r => r.kind === "knowledge_proposal");
const procedure = read("examples/procedure.json");
assert.ok(validateProcedure(procedure), ajv.errorsText(validateProcedure.errors));
for (const base of [proposal, revision]) {
  const local = { ...base, scope: "project:trial", knowledge_kind: "procedure" };
  accept({ ...local, procedure });
  rejectAt(local, "", "required");
  rejectAt({ ...local, procedure, knowledge_kind: "lesson" }, "", "not");
  const incomplete = structuredClone(procedure);
  delete incomplete.steps[0].on_failure;
  rejectAt({ ...local, procedure: incomplete }, "/procedure/steps/0", "required");
}
accept({ ...revision, scope: "global", knowledge_kind: "procedure", procedure });
rejectAt({ ...proposal, scope: "global", knowledge_kind: "procedure", procedure }, "/scope", "pattern");
const foreign = target.find(r => r.id === "e-target-check");
assert.equal(foreign.kind, "evidence");
assert.notEqual(foreign.scope, proposal.scope);
accept({ ...proposal, supporting_evidence_ids: [foreign.id] });

console.log(`Accepted ${origin.length} origin records, 1 request, ${target.length} target records and the wrong-scope control.`);
console.log(`Rejected ${cases.map(c => c.id).join(", ")} at their expected constraints and the invalid timestamp at /started_at.`);
console.log("Accepted the explicit preference declaration and correction and rejected all four malformed variants.");
console.log("Accepted the structured procedure in a proposal and revision and rejected incomplete and misplaced procedure bodies.");

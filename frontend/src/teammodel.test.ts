import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { ApiError, type Persona } from "./api.ts";
import { addableRoles, addProblem, briefStatus, deriveId, deskCount, hasFreeDesk, idProblem, isCustom, oldHostRoleFor, madeHostText, maxBrief, sentHomeText, noFreeDeskText, planFailure } from "./teammodel.ts";
import { team } from "./testing/floorkit.ts";

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const celeste: Persona = { id: "celeste", name: "Celeste", role: "pm", custom: true };
const full = (roster: Persona[]): Persona[] => [...roster, celeste, { ...celeste, id: "ada", name: "Ada" }];
const fields = { name: "Ada", id: "ada", role: "builder", brief: "" };

test("the desk count is the engine's cap", () => {
  const golden = readFileSync(new URL("../../domain/testdata/desks.txt", import.meta.url), "utf8").trim().split("\n").length;

  assert.equal(deskCount, golden);
  assert.equal(hasFreeDesk(roster), true);
  assert.equal(hasFreeDesk(full(roster)), false);
});

test("the old host takes the incoming role by default, or PM when that role cannot be chosen", () => {
  assert.equal(oldHostRoleFor("reviewer"), "reviewer");
  assert.equal(oldHostRoleFor("pm"), "pm");
  assert.equal(oldHostRoleFor("host"), "pm");
  assert.equal(oldHostRoleFor("mystery"), "pm");
});

test("the roles to add leave out the host and keep every other role by its title", () => {
  const values = addableRoles.map((choice) => choice.value);

  assert.ok(!values.includes("host"));
  assert.equal(values.length, 10);
  assert.deepEqual(addableRoles.find((choice) => choice.value === "pm"), { value: "pm", label: "PM" });
});

test("an id is derived from a name as lowercase letters, digits and hyphens", () => {
  assert.equal(deriveId("Celeste"), "celeste");
  assert.equal(deriveId("Big Head"), "big-head");
  assert.equal(deriveId("  Zoë  Ñandú! "), "zoe-nandu");
  assert.equal(deriveId("R2 D2"), "r2-d2");
  assert.equal(deriveId("---"), "");
  assert.equal(deriveId("日本語"), "");
  assert.equal(deriveId("a".repeat(40)).length, 32);
  assert.equal(deriveId(`${"a".repeat(31)} b`), "a".repeat(31));
});

test("an id is refused when empty, too long, badly spelled or taken", () => {
  assert.equal(idProblem("ada", roster), "");
  assert.match(idProblem("", roster), /Enter an id/);
  assert.match(idProblem("a".repeat(33), roster), /33 characters/);
  assert.match(idProblem("Ada", roster), /lowercase letters, digits and hyphens/);
  assert.match(idProblem("big head", roster), /lowercase letters/);
  assert.equal(idProblem("erlich", roster), "There is already a persona with that id.");
  for (const id of ["owner", "engine", "none"]) assert.equal(idProblem(id, roster), "That id is reserved.");
  assert.equal(idProblem("owner-2", roster), "");
});

test("adding is checked in the order the owner fills the form, and a full office has no free desk", () => {
  assert.equal(addProblem(fields, roster), null);
  assert.deepEqual(addProblem(fields, full(roster)), { field: "desk", text: noFreeDeskText });
  assert.deepEqual(addProblem({ ...fields, name: "  " }, roster), { field: "name", text: "Enter a name." });
  assert.equal(addProblem({ ...fields, id: "erlich" }, roster)?.field, "id");
  assert.equal(addProblem({ ...fields, role: "host" }, roster)?.field, "role");
  assert.equal(addProblem({ ...fields, brief: "x".repeat(maxBrief + 1) }, roster)?.field, "brief");
  assert.equal(addProblem({ ...fields, brief: "x".repeat(maxBrief) }, roster), null);
});

test("the engine's field errors read as plain sentences and its conflicts are shown as they are", () => {
  const fallback = () => "fallback";
  const invalid = (message: string, field: string) => new ApiError(400, "invalid", message, field);

  assert.equal(planFailure(invalid("name: is empty", "name"), fallback), "Name is empty.");
  assert.equal(planFailure(invalid("persona_id: is too long", "persona_id"), fallback), "Id is too long.");
  assert.equal(planFailure(invalid("brief: contains control characters", "brief"), fallback), "Brief contains control characters.");
  assert.equal(planFailure(invalid("role: cannot be host when adding. Add the persona, then use Make host on their card", "role"), fallback), "Role cannot be host when adding. Add the persona, then use Make host on their card.");
  assert.equal(planFailure(new ApiError(409, "conflict", "The office has no free desk."), (error) => (error as Error).message), "The office has no free desk.");
  assert.equal(planFailure(new Error("offline"), fallback), "fallback");
});

test("Make host says who is host now and what the old host became", () => {
  assert.equal(madeHostText({ name: "Celeste" }, { name: "Erlich" }, "pm"), "Celeste is now the host. Erlich is now PM.");
});

test("Send home says who was sent home and that their history, notes and memory are kept", () => {
  assert.equal(sentHomeText("Dinesh"), "Dinesh was sent home. Their history, notes and memory are kept.");
});

test("the brief counts characters, not bytes, trims like the engine and saves only a change within the limit", () => {
  assert.deepEqual(briefStatus("", ""), { count: "0 of 20,000 characters", length: 0, over: false, dirty: false, canSave: false, problem: "" });
  assert.equal(briefStatus("  héllo 🙂 ", "").length, 7);
  assert.equal(briefStatus("héllo", "héllo ").canSave, false);
  assert.equal(briefStatus("new", "old").canSave, true);
  assert.equal(briefStatus("", "old").canSave, true, "clearing is a change");
  const over = briefStatus("x".repeat(20001), "");
  assert.equal(over.over, true);
  assert.equal(over.canSave, false);
  assert.equal(over.problem, "The brief is 20,001 characters. The limit is 20,000.");
  assert.equal(briefStatus("x".repeat(20000), "").canSave, true);
});

test("custom is read from the persona and absent means not custom", () => {
  assert.equal(isCustom(celeste), true);
  assert.equal(isCustom(roster[0]), false);
});

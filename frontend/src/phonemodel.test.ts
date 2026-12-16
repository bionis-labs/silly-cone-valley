import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { addedText, alreadyThereText, phoneKeyFault, trimmedKey } from "./phonemodel.ts";

type Case = { name: string; line: string; parse_refused: string };

const golden = JSON.parse(readFileSync(new URL("../../domain/testdata/phone_keys.json", import.meta.url), "utf8")) as Case[];

const onlyTheEngineCanTell = new Set([
  "base64 with the wrong padding",
  "a truncated blob",
  "a blob with trailing bytes",
  "a blob that names another curve",
  "a blob whose inner type differs",
  "a point that is off the curve",
  "a point whose flag is not 0x04",
  "a point of the wrong length",
]);

test("the page refuses every line the engine refuses for its text, and accepts every line the engine accepts", () => {
  assert.ok(golden.length > 30);
  for (const entry of golden) {
    const fault = phoneKeyFault(entry.line);
    if (entry.parse_refused === "") assert.equal(fault, null, entry.name);
    else if (onlyTheEngineCanTell.has(entry.name)) assert.equal(fault, null, `${entry.name}: the page cannot tell without crypto`);
    else assert.notEqual(fault, null, entry.name);
  }
});

test("the page names what is wrong in plain words", () => {
  const blob = golden[0].line.split(" ")[1];
  const key = (comment: string) => `ecdsa-sha2-nistp256 ${blob}${comment}`;
  assert.equal(phoneKeyFault(""), "Paste the phone's key.");
  assert.equal(phoneKeyFault(`${key("")}\nmore`), "The key must be one line.");
  assert.equal(phoneKeyFault(`ssh-ed25519 ${blob}`), "The key must start with ecdsa-sha2-nistp256.");
  assert.equal(phoneKeyFault("ecdsa-sha2-nistp256"), "The key needs its second part, the base64 text after ecdsa-sha2-nistp256.");
  assert.equal(phoneKeyFault("ecdsa-sha2-nistp256 !!!"), "The key needs its second part, the base64 text after ecdsa-sha2-nistp256.");
  assert.equal(phoneKeyFault(key("  a")), "The name after the key cannot start or end with a space, or hold two spaces in a row.");
  assert.equal(phoneKeyFault(key(" a\u200bb")), "The name after the key has a hidden character.");
  assert.equal(phoneKeyFault(key(' say "hi"')), "The name after the key cannot hold a double quote.");
  assert.equal(phoneKeyFault(key(` ${"a".repeat(81)}`)), "The name after the key is at most 80 characters.");
  assert.equal(phoneKeyFault(key(` ${"é".repeat(80)}`)), null);
  assert.equal(phoneKeyFault(key(` ${"😀".repeat(80)}`)), null);
});

test("what a paste leaves around the key is trimmed before it is checked or sent", () => {
  assert.equal(trimmedKey("  ecdsa-sha2-nistp256 AAAA phone \n"), "ecdsa-sha2-nistp256 AAAA phone");
});

test("the two answers have their own words", () => {
  assert.equal(addedText(true), "Phone added.");
  assert.equal(addedText(false), alreadyThereText);
  assert.equal(alreadyThereText, "Already there. If the phone still cannot connect, the line written earlier may point to a different app location or port; remove it from ~/.ssh/authorized_keys and add the phone again.");
});

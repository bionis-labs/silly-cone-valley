import assert from "node:assert/strict";
import { test } from "node:test";

import { Store } from "../store.ts";
import { room, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountRoomNew } from "./roomnew.ts";

const page = installPage();

const people = team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder\ngilfoyle\tGilfoyle\treviewer\ncarla\tCarla\tbuilder");

type Control = TestElement & { disabled: boolean; value: string };

function open(personaId = "dinesh", answers: Parameters<typeof page.reset>[0] = {}) {
  page.reset(answers);
  const store = new Store();
  store.setPersonas(people);
  const host = new TestElement("section", page.fake);
  const stop = mountRoomNew(host as unknown as HTMLElement, store, personaId);
  const control = (id: string) => host.byId(id) as Control;
  const submit = async () => {
    host.find("form")[0].fire("submit");
    await page.settle();
  };
  return { host, stop, control, submit };
}

const alerts = (host: TestElement) => host.find("p").filter((node) => node.getAttribute("role") === "alert" && !node.hidden).map((node) => node.textContent);
const optionsOf = (select: TestElement) => select.find("option").map((option) => option.textContent);

test("two pickers list everyone but the host, the persona you came from is already chosen, and the topic is one line", () => {
  const { host, control, stop } = open("dinesh");

  assert.deepEqual(optionsOf(control("room-first")), ["Pick a persona", "Dinesh, builder", "Gilfoyle, reviewer", "Carla, builder"]);
  assert.equal(control("room-first").value, "dinesh");
  assert.equal(control("room-second").value, "");
  assert.equal(control("room-topic").getAttribute("maxlength"), "200");
  assert.equal(host.find("h1")[0].textContent, "Open a war room");
  stop();
});

test("each picker is named by its visible label alone, and the placeholder is an example, not an instruction", () => {
  const { host, control, stop } = open("dinesh");

  for (const [id, label] of [["room-first", "First persona, speaks first"], ["room-second", "Second persona"], ["room-topic", "Topic, one line"]]) {
    assert.equal(control(id).getAttribute("aria-label"), null, id);
    assert.equal(host.find("label").find((node) => node.getAttribute("for") === id)?.textContent, label);
  }
  assert.match(control("room-topic").getAttribute("placeholder") ?? "", /^For example: /);
  stop();
});

test("coming from nobody leaves both pickers empty, and the host as the persona you came from is not offered", () => {
  const { control, stop } = open("");
  assert.deepEqual([control("room-first").value, control("room-second").value], ["", ""]);
  stop();
  const fromHost = open("erlich");
  assert.equal(fromHost.control("room-first").value, "");
  fromHost.stop();
});

test("opening sends the two personas in the order picked and the topic, then goes to the room", async () => {
  const opened = room("new-room");
  const { control, submit, stop } = open("dinesh", { "/api/v1/commands": () => ({ status: 200, body: { result: opened } }) });
  control("room-second").value = "gilfoyle";
  control("room-topic").value = "  Who owns the limiter  ";

  await submit();

  assert.deepEqual(page.commands().map((call) => JSON.parse(call.body)), [{ type: "room.open", payload: { persona_ids: ["dinesh", "gilfoyle"], topic: "Who owns the limiter" } }]);
  assert.equal((globalThis as unknown as { window: { location: { hash: string } } }).window.location.hash, "#/rooms/new-room");
  stop();
});

test("a missing persona, the same persona twice or an empty topic is refused at the page with the reason, and nothing is sent", async () => {
  const { host, control, submit, stop } = open("dinesh");
  control("room-topic").value = "";

  await submit();
  assert.deepEqual(alerts(host), ["Pick two personas."]);
  assert.equal(page.fake.activeElement, control("room-second"));

  control("room-second").value = "dinesh";
  await submit();
  assert.deepEqual(alerts(host), ["Pick two different personas."]);

  control("room-second").value = "carla";
  await submit();
  assert.deepEqual(alerts(host), ["Write the topic they should settle."]);
  assert.equal(page.fake.activeElement, control("room-topic"));
  assert.equal(page.commands().length, 0);
  stop();
});

test("a refused open says why, keeps what was typed and leaves the button usable", async () => {
  const { host, control, submit, stop } = open("dinesh", {
    "/api/v1/commands": () => ({ status: 400, body: { error: { code: "invalid", message: "invalid: topic is one line of printable characters" } } }),
  });
  control("room-second").value = "gilfoyle";
  control("room-topic").value = "A topic";

  await submit();

  assert.deepEqual(alerts(host), ["topic is one line of printable characters"]);
  assert.equal(control("room-topic").value, "A topic");
  assert.equal(control("room-open").disabled, false);
  stop();
});

test("a second submit while the first is on its way sends nothing more", async () => {
  const { control, submit, stop } = open("dinesh", { "/api/v1/commands": () => ({ status: 200, body: { result: room("r") } }) });
  control("room-second").value = "gilfoyle";
  control("room-topic").value = "A topic";
  let release: () => void = () => {};
  page.gate = new Promise<void>((resolve) => (release = resolve));

  const first = submit();
  await page.settle();
  assert.equal(control("room-open").disabled, true);
  await submit();
  release();
  await first;

  assert.equal(page.commands().length, 1);
  stop();
});

test("a team with fewer than two personas besides the host says so", () => {
  page.reset({});
  const store = new Store();
  store.setPersonas(team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder"));
  const host = new TestElement("section", page.fake);
  const stop = mountRoomNew(host as unknown as HTMLElement, store, "dinesh");

  assert.ok(host.textContent.includes("A war room needs two personas besides the host."));
  assert.equal(host.find("p").find((node) => node.textContent.startsWith("A war room needs two"))?.hidden, false);
  stop();
});

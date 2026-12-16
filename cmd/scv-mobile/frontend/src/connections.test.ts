import assert from "node:assert/strict";
import { test } from "node:test";

import { installDocument, TestElement } from "../../../../frontend/src/testing/testdom.ts";
import type { Api, Host } from "./api.ts";
import {
  ADD_KEY_FIRST,
  CONFIRM_IT_IS_YOU,
  COPY_FAULT,
  droppedId,
  droppedText,
  UNLOCK_CHANGED,
  mountConnections,
  PAIR_AGAIN_ASK,
  PAIR_STEPS,
  parsePort,
  PORT_FAULT,
  repairFor,
  SEE_PAIR,
  unwrapped,
} from "./connections.ts";

const home: Host = { id: "aa11", name: "Home Mac", address: "home.test:22", user: "alex", pinned: true };
const work: Host = { id: "bb22", name: "Work Mac", address: "work.example.com:2222", user: "ruby", pinned: false };
const KEY = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBExample scv-phone";

type Calls = [string, ...unknown[]][];

function setup(options: { hosts?: Host[]; invalidated?: boolean; fragment?: string; overrides?: Partial<Api>; copyFails?: boolean } = {}) {
  const fake = installDocument();
  const root = new TestElement("main", fake);
  const region = new TestElement("p", fake);
  const calls: Calls = [];
  const copied: string[] = [];
  const spoken: string[] = [];
  Object.defineProperty(region, "textContent", {
    get: () => spoken.at(-1) ?? "",
    set: (text: string) => void (text !== "" && spoken.push(text)),
  });
  const api: Api = {
    hosts: async () => options.hosts ?? [],
    addHost: async (name, host, port, user) => {
      calls.push(["addHost", name, host, port, user]);
      return { id: "cc33", name, address: `${host}:${port}`, user, pinned: false };
    },
    removeHost: async (id) => void calls.push(["removeHost", id]),
    connect: async (id) => void calls.push(["connect", id]),
    pairingKey: async () => KEY,
    pairAgain: async () => void calls.push(["pairAgain"]),
    keyInvalidated: async () => options.invalidated ?? false,
    ...options.overrides,
  };
  const view = mountConnections({
    root: root as unknown as HTMLElement,
    region: region as unknown as HTMLElement,
    api,
    copy: async (text) => {
      if (options.copyFails) throw new Error("denied");
      copied.push(text);
    },
    fragment: options.fragment ?? "",
  });
  const buttons = (label: string) => root.find("button").filter((button) => button.textContent === label);
  const button = (label: string) => buttons(label)[0]!;
  const card = (name: string) => root.find("li").find((item) => item.find("h3")[0]?.textContent === name)!;
  const inputs = Object.fromEntries(root.find("input").map((input) => [input.id, input as TestElement & { value: string }]));
  const settle = async () => {
    for (let i = 0; i < 6; i++) await new Promise((resolve) => setTimeout(resolve, 1));
  };
  const visibleText = () => root.find("*").filter((node) => node.checkVisibility() && node.tag === "p").map((node) => node.textContent);
  return { fake, root, calls, copied, spoken, view, buttons, button, card, inputs, settle, visibleText, form: root.find("form")[0] };
}

test("the model reads ports, repairs, fragments and sentences the way the engine writes them", () => {
  assert.equal(parsePort("22"), 22);
  assert.equal(parsePort(" 65535 "), 65535);
  for (const bad of ["", "0", "65536", "22.5", "-1", "ssh", "2 2", "123456", "٢٢"]) assert.equal(parsePort(bad), null, bad);
  assert.equal(repairFor("The host did not accept this phone's key, so nothing connected."), "add-key");
  assert.equal(repairFor("The phone's fingerprints or face unlock changed, so the key no longer works."), "new-key");
  assert.equal(repairFor("You cancelled the sign-in, so nothing connected."), null);
  assert.equal(droppedId("#dropped=ab%2Fcd"), "ab/cd");
  assert.equal(droppedId("#dropped=%E0%A4%A"), null);
  assert.equal(droppedId("#other=1"), null);
});

test("the page names itself and, with no hosts, says so", async () => {
  const page = setup();
  await page.view.ready;
  assert.equal(page.root.find("h1").length, 1);
  assert.equal(page.root.find("h1")[0].textContent, "Silly-Cone Valley on your Mac");
  assert.ok(page.visibleText().includes("Connect to a Mac you own."));
  assert.ok(page.visibleText().includes("No Macs saved yet. Add one below."));
  assert.equal(page.root.find("li").length, 0);
});

test("a list of saved Macs that cannot be read says so beside the list and announces it", async () => {
  const page = setup({ overrides: { hosts: async () => Promise.reject(new Error("Could not read the saved hosts.")) } });
  await page.view.ready;
  assert.ok(page.visibleText().includes("Could not read the saved hosts."));
  assert.deepEqual(page.spoken, ["Could not read the saved hosts."]);
});

test("each host is a card with its address and whether its host key is saved", async () => {
  const page = setup({ hosts: [home, work] });
  await page.view.ready;
  assert.equal(page.root.find("li").length, 2);
  assert.deepEqual(page.card("Home Mac").find("p").map((p) => p.textContent).slice(0, 2), ["alex@home.test:22", "Host key saved"]);
  assert.equal(page.card("Work Mac").find("p")[1].textContent, "Host key not saved yet");
  assert.ok(!page.visibleText().includes("No Macs saved yet. Add one below."));
});

test("a stored name with markup and a user that looks like an option render as inert text", async () => {
  const hostile: Host = { id: "dd44", name: "<script>alert(1)</script>", address: "x.example:22", user: "-oProxyCommand=x", pinned: false };
  const page = setup({ hosts: [hostile] });
  await page.view.ready;
  assert.equal(page.root.find("script").length, 0);
  assert.equal(page.root.find("h3")[0].textContent, "<script>alert(1)</script>");
  assert.equal(page.card("<script>alert(1)</script>").find("p")[0].textContent, "-oProxyCommand=x@x.example:22");
});

test("a port that is not a number from 1 to 65535 is refused beside the field, focuses it and calls nothing", async () => {
  const page = setup();
  await page.view.ready;
  page.inputs["add-name"].value = "Mac";
  page.inputs["add-address"].value = "mac.local";
  page.inputs["add-user"].value = "alex";
  page.inputs["add-port"].value = "99999";
  page.form.fire("submit");
  await page.settle();
  assert.deepEqual(page.calls, []);
  const fault = page.root.find("p").find((p) => p.id === "add-port-error")!;
  assert.equal(fault.textContent, PORT_FAULT);
  assert.ok(!fault.hidden);
  assert.equal(page.fake.activeElement, page.inputs["add-port"]);
  assert.equal(page.inputs["add-port"].getAttribute("aria-invalid"), "true");
  assert.equal(page.inputs["add-port"].getAttribute("aria-describedby"), "add-port-error");
});

test("a saved host announces itself, clears the form, and puts focus on its Connect button", async () => {
  const page = setup({ hosts: [home] });
  await page.view.ready;
  page.inputs["add-name"].value = " Work Mac ";
  page.inputs["add-address"].value = "work.example.com";
  page.inputs["add-port"].value = "2222";
  page.inputs["add-user"].value = "ruby";
  page.form.fire("submit");
  await page.settle();
  assert.deepEqual(page.calls, [["addHost", "Work Mac", "work.example.com", 2222, "ruby"]]);
  assert.equal(page.spoken.at(-1), "Added Work Mac.");
  assert.equal(page.fake.activeElement, page.card("Work Mac").find("button")[0]);
  assert.equal(page.card("Work Mac").find("button")[0].textContent, "Connect");
  assert.deepEqual([page.inputs["add-name"].value, page.inputs["add-address"].value, page.inputs["add-port"].value, page.inputs["add-user"].value], ["", "", "22", ""]);
});

test("the engine's refusal of a new host shows beside the form and keeps what was typed", async () => {
  const sentence = "A user is 1 to 32 characters of letters, digits, dots, underscores and hyphens.";
  const page = setup({ overrides: { addHost: async () => Promise.reject(new Error(sentence)) } });
  await page.view.ready;
  page.inputs["add-name"].value = "Mac";
  page.inputs["add-address"].value = "mac.local";
  page.inputs["add-user"].value = "bad user";
  page.form.fire("submit");
  await page.settle();
  assert.ok(page.visibleText().includes(sentence));
  assert.equal(page.inputs["add-user"].value, "bad user");
  assert.equal(page.root.find("li").length, 0);
});

test("showing the key puts it in a code block and Copy sends it to the clipboard", async () => {
  const page = setup();
  await page.view.ready;
  assert.equal(page.root.find("code")[0].textContent, "");
  page.button("Show this phone's key").fire("click");
  await page.settle();
  assert.equal(page.root.find("code")[0].textContent, KEY);
  assert.ok(page.visibleText().includes(PAIR_STEPS));
  assert.equal(PAIR_STEPS, "On your Mac, open Silly-Cone Valley, go to Settings, Phone, paste this key and choose Add this phone.");
  page.button("Copy").fire("click");
  await page.settle();
  assert.deepEqual(page.copied, [KEY]);
  assert.ok(page.visibleText().includes("Copied."));
});

test("when the clipboard refuses, the page says to copy by hand", async () => {
  const page = setup({ copyFails: true });
  await page.view.ready;
  page.button("Show this phone's key").fire("click");
  await page.settle();
  page.button("Copy").fire("click");
  await page.settle();
  assert.deepEqual(page.copied, []);
  assert.ok(page.visibleText().includes(COPY_FAULT));
  assert.equal(page.spoken.at(-1), COPY_FAULT);
});

test("Connect asks the owner to confirm it is them while it waits, announces it once, and comes back ready after a cancelled prompt", async () => {
  const cancelled = "You cancelled the sign-in, so nothing connected.";
  let refuse: (error: Error) => void = () => {};
  const page = setup({ hosts: [home], overrides: { connect: () => new Promise<void>((_, reject) => void (refuse = reject)) } });
  await page.view.ready;
  const connect = page.card("Home Mac").find("button")[0] as TestElement;
  connect.fire("click");
  await page.settle();
  assert.ok(connect.disabled);
  assert.ok(page.visibleText().includes(CONFIRM_IT_IS_YOU));
  assert.deepEqual(page.spoken, [CONFIRM_IT_IS_YOU]);
  refuse(new Error(cancelled));
  await page.settle();
  assert.ok(!connect.disabled);
  assert.ok(page.visibleText().includes(cancelled));
  assert.ok(!page.visibleText().includes(CONFIRM_IT_IS_YOU));
  assert.equal(page.root.find("section").find((s) => s.id === "pair")!.getAttribute("data-attention"), null);
});

test("a key the host does not accept, or one a change of fingerprints or face unlock invalidated, highlights Pair this phone with its own sentence", async () => {
  const notAccepted = "The host did not accept this phone's key, so nothing connected. Check the user name in the saved host.";
  const page = setup({ hosts: [home], overrides: { connect: async () => Promise.reject(new Error(notAccepted)) } });
  await page.view.ready;
  page.card("Home Mac").find("button")[0].fire("click");
  await page.settle();
  const pair = page.root.find("section").find((s) => s.id === "pair")!;
  assert.equal(pair.getAttribute("data-attention"), "true");
  assert.ok(page.visibleText().includes(notAccepted));
  assert.ok(page.visibleText().includes(ADD_KEY_FIRST));
  assert.equal(page.button("Show this phone's key").getAttribute("data-kind"), "primary");

  const invalidated = setup({ hosts: [home], overrides: { connect: async () => Promise.reject(new Error("The phone's fingerprints or face unlock changed, so the key no longer works. Pair this phone again from the connections page.")) } });
  await invalidated.view.ready;
  invalidated.card("Home Mac").find("button")[0].fire("click");
  await invalidated.settle();
  assert.ok(invalidated.visibleText().includes(UNLOCK_CHANGED));
  assert.equal(invalidated.button("Pair again").getAttribute("data-kind"), "primary");
});

test("a key invalidated before any connect is flagged when the page opens", async () => {
  const page = setup({ invalidated: true });
  await page.view.ready;
  assert.ok(page.visibleText().includes(UNLOCK_CHANGED));
  assert.equal(page.button("Pair again").getAttribute("data-kind"), "primary");
});

test("Remove asks first: Keep leaves the host, Remove calls the engine once and drops the card", async () => {
  const page = setup({ hosts: [home, work] });
  await page.view.ready;
  const card = page.card("Home Mac");
  const remove = card.find("button")[1];
  remove.fire("click");
  assert.ok(page.visibleText().includes("Remove Home Mac? Its saved host key is forgotten."));
  card.find("button").find((b) => b.textContent === "Keep")!.fire("click");
  await page.settle();
  assert.deepEqual(page.calls, []);
  assert.equal(page.root.find("li").length, 2);
  assert.equal(page.fake.activeElement, remove);
  assert.ok(!page.visibleText().includes("Remove Home Mac? Its saved host key is forgotten."));

  remove.fire("click");
  const confirm = card.find("button").find((b) => b.textContent === "Remove" && b !== remove)!;
  assert.equal(confirm.getAttribute("aria-label"), "Remove Home Mac");
  confirm.fire("click");
  if (!(confirm as TestElement).disabled) confirm.fire("click");
  await page.settle();
  assert.deepEqual(page.calls, [["removeHost", "aa11"]]);
  assert.equal(page.root.find("li").length, 1);
  assert.equal(page.spoken.at(-1), "Removed Home Mac.");
  assert.equal(page.fake.activeElement?.id, "hosts-heading");
});

test("the last host removed brings the empty line back", async () => {
  const page = setup({ hosts: [home] });
  await page.view.ready;
  const card = page.card("Home Mac");
  card.find("button")[1].fire("click");
  card.find("button").find((b) => b.textContent === "Remove" && b !== card.find("button")[1])!.fire("click");
  await page.settle();
  assert.ok(page.visibleText().includes("No Macs saved yet. Add one below."));
});

test("Pair again asks first, Keep changes nothing, and Make new key shows the new key and clears the highlight", async () => {
  const page = setup({ invalidated: true });
  await page.view.ready;
  page.button("Pair again").fire("click");
  assert.ok(page.visibleText().includes(PAIR_AGAIN_ASK));
  page.button("Keep").fire("click");
  assert.deepEqual(page.calls, []);
  assert.ok(!page.visibleText().includes(PAIR_AGAIN_ASK));
  page.button("Pair again").fire("click");
  page.button("Make new key").fire("click");
  await page.settle();
  assert.deepEqual(page.calls, [["pairAgain"]]);
  assert.equal(page.root.find("code")[0].textContent, KEY);
  assert.equal(page.root.find("section").find((s) => s.id === "pair")!.getAttribute("data-attention"), null);
  assert.ok(!page.visibleText().includes(UNLOCK_CHANGED));
  assert.equal(page.spoken.at(-1), "Made a new key. Add it on your Mac.");
});

test("a dropped connection shows its banner and focuses that host's Connect", async () => {
  const page = setup({ hosts: [home, work], fragment: "#dropped=bb22" });
  await page.view.ready;
  const text = droppedText("Work Mac");
  assert.equal(text, "The connection to Work Mac dropped. Connect again to continue.");
  assert.ok(page.visibleText().includes(text));
  assert.equal(page.fake.activeElement, page.card("Work Mac").find("button")[0]);
  page.view.dropped("#dropped=aa11");
  assert.ok(page.visibleText().includes(droppedText("Home Mac")));
  assert.equal(page.fake.activeElement, page.card("Home Mac").find("button")[0]);
  assert.equal(page.spoken.at(-1), droppedText("Home Mac"));
});

test("a drop for a host that is gone still says so without moving focus", async () => {
  const page = setup({ hosts: [home], fragment: "#dropped=zz99" });
  await page.view.ready;
  assert.ok(page.visibleText().includes(droppedText("your Mac")));
  assert.equal(page.fake.activeElement, null);
});

test("no web address with a session token ever shows, whatever the flow", async () => {
  const page = setup({ hosts: [home], overrides: { connect: async () => Promise.reject(new Error("Could not connect to Home Mac: the host is down")) } });
  await page.view.ready;
  page.card("Home Mac").find("button")[0].fire("click");
  page.button("Show this phone's key").fire("click");
  await page.settle();
  const everything = page.root.textContent + page.spoken.join(" ");
  assert.ok(!everything.includes("#t="));
  assert.ok(!everything.includes("TOKEN"));
  assert.ok(!everything.includes("http"));
});

const WRAP = "Binding call failed: Bound method returned an error: ";

test("the wrappers Wails puts round a Go error are taken off, whichever it used", () => {
  assert.equal(unwrapped(`${WRAP}You cancelled the sign-in, so nothing connected.`), "You cancelled the sign-in, so nothing connected.");
  assert.equal(unwrapped("Binding call failed: failed to call binding: boom"), "boom");
  assert.equal(unwrapped("Binding call failed: unknown bound method name 'x'"), "unknown bound method name 'x'");
  assert.equal(unwrapped("A user is 1 to 32 characters."), "A user is 1 to 32 characters.");
});

test("an error that arrives wrapped, as on Android, shows the engine's sentence and still highlights Pair this phone", async () => {
  const notAccepted = "The host did not accept this phone's key, so nothing connected. Check the user name in the saved host.";
  const page = setup({ hosts: [home], overrides: { connect: async () => Promise.reject(new Error(WRAP + notAccepted)) } });
  await page.view.ready;
  page.card("Home Mac").find("button")[0].fire("click");
  await page.settle();
  assert.ok(page.visibleText().includes(notAccepted));
  assert.ok(!page.root.textContent.includes("Binding call failed"));
  assert.equal(page.root.find("section").find((s) => s.id === "pair")!.getAttribute("data-attention"), "true");

  const invalidated = setup({ hosts: [home], overrides: { connect: async () => Promise.reject(new Error(WRAP + "The phone's fingerprints or face unlock changed, so the key no longer works. Pair this phone again from the connections page.")) } });
  await invalidated.view.ready;
  invalidated.card("Home Mac").find("button")[0].fire("click");
  await invalidated.settle();
  assert.ok(!invalidated.root.textContent.includes("Binding call failed"));
  assert.ok(invalidated.visibleText().includes(UNLOCK_CHANGED));

  const refused = setup({ overrides: { addHost: async () => Promise.reject(new Error(WRAP + "A host is required.")) } });
  await refused.view.ready;
  refused.form.fire("submit");
  await refused.settle();
  assert.ok(refused.visibleText().includes("A host is required."));
  assert.ok(!refused.root.textContent.includes("Binding call failed"));
});

test("a button that an error brings back gets focus again", async () => {
  const page = setup({
    hosts: [home],
    overrides: {
      connect: async () => Promise.reject(new Error("The sign-in timed out before you confirmed it, so nothing connected.")),
      addHost: async () => Promise.reject(new Error("A host is required.")),
      pairingKey: async () => Promise.reject(new Error("The phone's key could not be read.")),
    },
  });
  await page.view.ready;
  const connect = page.card("Home Mac").find("button")[0];
  connect.fire("click");
  await page.settle();
  assert.equal(page.fake.activeElement, connect);

  page.form.fire("submit");
  await page.settle();
  assert.equal(page.fake.activeElement, page.button("Add this Mac"));

  page.button("Show this phone's key").fire("click");
  await page.settle();
  assert.equal(page.fake.activeElement, page.button("Show this phone's key"));
});

test("a failed Make new key puts focus back on Pair again", async () => {
  const page = setup({ overrides: { pairAgain: async () => Promise.reject(new Error("The phone's key could not be made.")) } });
  await page.view.ready;
  page.button("Pair again").fire("click");
  page.button("Make new key").fire("click");
  await page.settle();
  assert.equal(page.fake.activeElement, page.button("Pair again"));
  assert.ok(page.visibleText().includes("The phone's key could not be made."));
});

test("when a connect error points at Pair this phone, a line says so and the panel scrolls into view after the sentence is announced", async () => {
  const notAccepted = "The host did not accept this phone's key, so nothing connected.";
  const page = setup({ hosts: [home], overrides: { connect: async () => Promise.reject(new Error(notAccepted)) } });
  await page.view.ready;
  const pair = page.root.find("section").find((s) => s.id === "pair")!;
  page.card("Home Mac").find("button")[0].fire("click");
  await page.settle();
  assert.equal(SEE_PAIR, "See Pair this phone below.");
  assert.ok(page.visibleText().includes(SEE_PAIR));
  assert.deepEqual(pair.scrolled, [{ block: "nearest", behavior: "auto" }]);
  assert.equal(page.spoken.at(-1), notAccepted);
});

test("an error that has nothing to do with the key neither adds the line nor scrolls", async () => {
  const page = setup({ hosts: [home], overrides: { connect: async () => Promise.reject(new Error("Could not connect to Home Mac: the host is down")) } });
  await page.view.ready;
  page.card("Home Mac").find("button")[0].fire("click");
  await page.settle();
  assert.ok(!page.visibleText().includes(SEE_PAIR));
  assert.deepEqual(page.root.find("section").find((s) => s.id === "pair")!.scrolled, []);
});

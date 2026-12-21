import assert from "node:assert/strict";
import { test } from "node:test";

import { installDocument, TestElement } from "../testing/testdom.ts";
import {
  switchId,
  switchName,
  groupCode,
  mountConnections,
  NO_REMOTES,
  numberAnnouncement,
  LOCK_WINDOWS,
  PAIR_AGAIN_ASK,
  PAIR_HEADING,
  PAIR_WAITING,
  pairingText,
  parsePort,
  PORT_FAULT,
  repairFor,
  unwrapped,
  type Api,
  type Host,
} from "./remoteconnections.ts";

const home: Host = { id: "aa11", name: "Home Remote", address: "home.test:22", user: "alex", pinned: true };
const work: Host = { id: "bb22", name: "Work Remote", address: "work.example.com:2222", user: "ruby", pinned: false };

type Calls = [string, ...unknown[]][];

function setup(options: { hosts?: Host[]; window?: number; fragment?: string; overrides?: Partial<Api> } = {}) {
  const fake = installDocument();
  const root = new TestElement("main", fake);
  const region = new TestElement("p", fake);
  const calls: Calls = [];
  const spoken: string[] = [];
  const cancels: string[] = [];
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
    pairBegin: async (id) => {
      calls.push(["pairBegin", id]);
      return "482913";
    },
    pairFinish: async (match) => {
      calls.push(["pairFinish", match]);
      return match ? "Added. Tap Connect." : "Nothing was added. Pairing stopped.";
    },
    pairCancel: async () => void cancels.push("cancel"),
    pairAgain: async () => void calls.push(["pairAgain"]),
    lockWindow: async () => options.window ?? 28800,
    setLockWindow: async (seconds) => void calls.push(["setLockWindow", seconds]),
    ...options.overrides,
  };
  const view = mountConnections({
    root: root as unknown as HTMLElement,
    region: region as unknown as HTMLElement,
    api,
    fragment: options.fragment ?? "",
  });
  const button = (label: string) => root.find("button").find((item) => item.getAttribute("aria-label") === label || item.textContent === label)!;
  const row = (name: string) => root.find("li").find((item) => item.find("span").some((span) => span.className === "row-title" && span.textContent === name))!;
  const rowButton = (name: string, label: string) => row(name).find("button").find((item) => item.getAttribute("aria-label") === label || item.textContent === label)!;
  const status = (name: string) => row(name).find("p").find((item) => item.className === "pair-status")!;
  const inputs = Object.fromEntries(root.find("input").map((input) => [input.id, input as TestElement & { value: string }]));
  const settle = async () => {
    for (let i = 0; i < 6; i++) await new Promise((resolve) => setTimeout(resolve, 1));
  };
  const visibleText = () => root.find("*").filter((node) => node.checkVisibility() && node.tag === "p").map((node) => node.textContent);
  const keySection = () => root.find("ul").find((list) => list.id === "pair")!;
  return { fake, root, calls, cancels, spoken, view, button, row, rowButton, status, inputs, settle, visibleText, keySection, form: root.find("form")[0] };
}

test("the model reads ports, repairs, fragments and sentences the way the engine writes them", () => {
  assert.equal(parsePort("22"), 22);
  assert.equal(parsePort(" 65535 "), 65535);
  for (const bad of ["", "0", "65536", "22.5", "-1", "ssh", "2 2", "123456", "٢٢"]) assert.equal(parsePort(bad), null, bad);
  assert.equal(repairFor("The host did not accept this phone's key, so nothing connected."), "add-key");
  assert.equal(repairFor("You cancelled the sign-in, so nothing connected."), null);
  assert.equal(switchId("#switch=bb22"), "bb22");
  assert.equal(switchId("#switch=%E0%A4%A"), null);
  assert.equal(switchId("#other=bb22"), null);
  assert.equal(switchId("#switch=bb22&name=Work%20Remote"), "bb22");
  assert.equal(switchName("#switch=bb22&name=Work%20Remote"), "Work Remote");
  assert.equal(switchName("#switch=bb22"), null);
});

test("a code is shown as two groups of three digits and read digit by digit", () => {
  assert.deepEqual(groupCode("482913"), ["482", "913"]);
  assert.deepEqual(groupCode("4829"), ["4829"]);
  assert.equal(PAIR_HEADING, "Does the remote show the same number?");
  assert.equal(numberAnnouncement("482913"), "The number is 4 8 2, 9 1 3. Does the remote show the same number?");
});

test("with no remotes the page says so and opens the form, with nothing to cancel back to", async () => {
  const page = setup();
  await page.view.ready;
  assert.equal(page.root.find("h1").length, 1);
  assert.equal(page.root.find("h1")[0].textContent, "Silly-Cone Valley");
  assert.ok(page.visibleText().includes(NO_REMOTES));
  assert.ok(page.form.checkVisibility());
  assert.ok(!page.button("Add a Remote").checkVisibility());
  assert.ok(!page.button("Cancel").checkVisibility());
  assert.deepEqual(page.cancels, ["cancel"]);
});

test("a list of saved remotes that cannot be read says so beside the list and announces it", async () => {
  const page = setup({ overrides: { hosts: async () => Promise.reject(new Error("Could not read the saved hosts.")) } });
  await page.view.ready;
  assert.ok(page.visibleText().includes("Could not read the saved hosts."));
  assert.deepEqual(page.spoken, ["Could not read the saved hosts."]);
});

test("a saved remote is one row with its name and address and two icon buttons, Connect and Edit", async () => {
  const page = setup({ hosts: [home, work] });
  await page.view.ready;
  assert.deepEqual(
    page.row("Home Remote").find("span").map((span) => span.textContent),
    ["Home Remote", "alex@home.test:22"],
  );
  assert.equal(page.row("Work Remote").find("span")[1].textContent, "ruby@work.example.com:2222");
  assert.deepEqual(
    page.row("Home Remote").find("button").filter((item) => item.checkVisibility()).map((item) => item.getAttribute("aria-label")),
    ["Connect to Home Remote", "Edit Home Remote"],
  );
  assert.ok(!page.visibleText().includes(NO_REMOTES));
  assert.ok(!page.form.checkVisibility());
  assert.ok(page.button("Add a Remote").checkVisibility());
});

test("a stored name with markup and a user that looks like an option render as inert text", async () => {
  const hostile: Host = { id: "dd44", name: "<script>alert(1)</script>", address: "x.example:22", user: "-oProxyCommand=x", pinned: false };
  const page = setup({ hosts: [hostile] });
  await page.view.ready;
  assert.equal(page.root.find("script").length, 0);
  assert.equal(page.row("<script>alert(1)</script>").find("span")[1].textContent, "-oProxyCommand=x@x.example:22");
});

test("a port that is not a number from 1 to 65535 is refused beside the field, focuses it and calls nothing", async () => {
  const page = setup();
  await page.view.ready;
  page.inputs["add-name"].value = "Remote";
  page.inputs["add-address"].value = "remote.local";
  page.inputs["add-user"].value = "alex";
  page.inputs["add-port"].value = "99999";
  page.form.fire("submit");
  await page.settle();
  assert.deepEqual(page.calls, []);
  const fault = page.root.find("p").find((p) => p.id === "add-port-error")!;
  assert.equal(fault.textContent, PORT_FAULT);
  assert.ok(fault.checkVisibility());
  assert.equal(page.inputs["add-port"].getAttribute("aria-invalid"), "true");
  assert.equal(page.inputs["add-port"].getAttribute("aria-describedby"), "add-port-error");
  assert.equal(page.fake.activeElement, page.inputs["add-port"]);

  page.inputs["add-port"].value = "22";
  page.form.fire("submit");
  await page.settle();
  assert.equal(page.inputs["add-port"].getAttribute("aria-invalid"), null);
  assert.ok(!fault.checkVisibility());
});

test("adding a remote saves it, closes the form and starts pairing it on the spot", async () => {
  const page = setup({ hosts: [home] });
  await page.view.ready;
  page.inputs["add-name"].value = " Work Remote ";
  page.inputs["add-address"].value = "work.example.com";
  page.inputs["add-port"].value = "2222";
  page.inputs["add-user"].value = "ruby";
  page.form.fire("submit");
  await page.settle();
  assert.deepEqual(page.calls, [
    ["addHost", "Work Remote", "work.example.com", 2222, "ruby"],
    ["pairBegin", "cc33"],
  ]);
  assert.deepEqual(page.spoken, ["Added Work Remote.", pairingText("Work Remote"), numberAnnouncement("482913")]);
  assert.ok(!page.form.checkVisibility());
  assert.deepEqual([page.inputs["add-name"].value, page.inputs["add-address"].value, page.inputs["add-port"].value, page.inputs["add-user"].value], ["", "", "22", ""]);
  assert.deepEqual(
    page.row("Work Remote").find("span").filter((span) => span.getAttribute("aria-hidden") === "true").map((span) => span.textContent),
    ["482", "913"],
  );
  assert.equal(page.fake.activeElement, page.status("Work Remote"));
  assert.equal(page.status("Work Remote").textContent, PAIR_HEADING);
});

test("the engine's refusal of a new remote shows beside the form and keeps what was typed", async () => {
  const sentence = "A user is 1 to 32 characters of letters, digits, dots, underscores and hyphens.";
  const page = setup({ overrides: { addHost: async () => Promise.reject(new Error(sentence)) } });
  await page.view.ready;
  page.inputs["add-name"].value = "Remote";
  page.inputs["add-address"].value = "remote.local";
  page.inputs["add-user"].value = "bad user";
  page.form.fire("submit");
  await page.settle();
  assert.ok(page.visibleText().includes(sentence));
  assert.equal(page.inputs["add-user"].value, "bad user");
  assert.equal(page.root.find("li").filter((item) => item.getAttribute("data-host-id") !== null).length, 0);
  assert.equal(page.fake.activeElement, page.button("Add and pair"));
  assert.deepEqual(page.calls, []);
});

test("Add a Remote opens the form and Cancel closes it again", async () => {
  const page = setup({ hosts: [home] });
  await page.view.ready;
  page.button("Add a Remote").fire("click");
  assert.ok(page.form.checkVisibility());
  assert.ok(!page.button("Add a Remote").checkVisibility());
  assert.equal(page.fake.activeElement, page.inputs["add-name"]);
  page.button("Cancel").fire("click");
  assert.ok(!page.form.checkVisibility());
  assert.equal(page.fake.activeElement, page.button("Add a Remote"));
});

test("Edit opens a row's panel with Pair again and the trash can, and closes it again", async () => {
  const page = setup({ hosts: [home] });
  await page.view.ready;
  const edit = page.rowButton("Home Remote", "Edit Home Remote");
  assert.equal(edit.getAttribute("aria-expanded"), "false");
  assert.ok(!page.rowButton("Home Remote", "Pair again").checkVisibility());
  edit.fire("click");
  assert.equal(edit.getAttribute("aria-expanded"), "true");
  assert.ok(page.rowButton("Home Remote", "Pair again").checkVisibility());
  assert.ok(page.rowButton("Home Remote", "Remove Home Remote").checkVisibility());
  edit.fire("click");
  assert.equal(edit.getAttribute("aria-expanded"), "false");
  assert.ok(!page.rowButton("Home Remote", "Pair again").checkVisibility());
});

test("the trash can asks first: Keep leaves the remote, Remove calls the engine once and drops the row", async () => {
  const page = setup({ hosts: [home, work] });
  await page.view.ready;
  page.rowButton("Home Remote", "Edit Home Remote").fire("click");
  const trash = page.rowButton("Home Remote", "Remove Home Remote");
  trash.fire("click");
  assert.ok(page.visibleText().includes("Remove Home Remote?"));
  assert.ok(!trash.checkVisibility());
  assert.equal(page.fake.activeElement, page.rowButton("Home Remote", "Remove"));

  page.rowButton("Home Remote", "Keep").fire("click");
  assert.deepEqual(page.calls, []);
  assert.ok(trash.checkVisibility());
  assert.equal(page.fake.activeElement, trash);

  trash.fire("click");
  page.rowButton("Home Remote", "Remove").fire("click");
  await page.settle();
  assert.deepEqual(page.calls, [["removeHost", "aa11"]]);
  assert.equal(page.root.find("li").filter((item) => item.find("span").some((span) => span.textContent === "Home Remote")).length, 0);
  assert.equal(page.spoken.at(-1), "Removed Home Remote.");
  assert.equal(page.fake.activeElement, page.root.find("h1")[0]);
});

test("removing the last remote brings back the empty line and the form", async () => {
  const page = setup({ hosts: [home] });
  await page.view.ready;
  page.rowButton("Home Remote", "Edit Home Remote").fire("click");
  page.rowButton("Home Remote", "Remove Home Remote").fire("click");
  page.rowButton("Home Remote", "Remove").fire("click");
  await page.settle();
  assert.ok(page.visibleText().includes(NO_REMOTES));
  assert.ok(page.form.checkVisibility());
});

test("a Remove the engine refuses shows its sentence and puts focus back on the trash can", async () => {
  const sentence = "The saved Macs could not be written.";
  const page = setup({ hosts: [home], overrides: { removeHost: async () => Promise.reject(new Error(sentence)) } });
  await page.view.ready;
  page.rowButton("Home Remote", "Edit Home Remote").fire("click");
  page.rowButton("Home Remote", "Remove Home Remote").fire("click");
  page.rowButton("Home Remote", "Remove").fire("click");
  await page.settle();
  assert.ok(page.visibleText().includes(sentence));
  assert.equal(page.fake.activeElement, page.rowButton("Home Remote", "Remove Home Remote"));
  assert.ok(page.row("Home Remote"));
});

test("Connect disables its button while it waits, says nothing extra, and comes back ready after a failure", async () => {
  const failed = "Could not connect to Home Remote: the host is down";
  let refuse: (error: Error) => void = () => {};
  const page = setup({ hosts: [home], overrides: { connect: () => new Promise<void>((_, reject) => void (refuse = reject)) } });
  await page.view.ready;
  const connect = page.rowButton("Home Remote", "Connect to Home Remote");
  connect.fire("click");
  await page.settle();
  assert.ok((connect as TestElement).disabled);
  assert.deepEqual(page.spoken, []);
  refuse(new Error(failed));
  await page.settle();
  assert.ok(!(connect as TestElement).disabled);
  assert.ok(page.visibleText().includes(failed));
  assert.equal(page.fake.activeElement, connect);
  assert.ok(!page.rowButton("Home Remote", "Pair again").checkVisibility());
});

test("a key the host does not accept opens that remote's panel with Pair again as the main button", async () => {
  const notAccepted = "The host did not accept this phone's key, so nothing connected. Check the user name in the saved host.";
  const page = setup({ hosts: [home], overrides: { connect: async () => Promise.reject(new Error(notAccepted)) } });
  await page.view.ready;
  page.rowButton("Home Remote", "Connect to Home Remote").fire("click");
  await page.settle();
  const pairAgain = page.rowButton("Home Remote", "Pair again");
  assert.ok(page.visibleText().includes(notAccepted));
  assert.ok(pairAgain.checkVisibility());
  assert.equal(pairAgain.className, "has-icon primary");
  assert.equal(page.fake.activeElement, pairAgain);
  assert.deepEqual(page.keySection().scrolled, []);
});

test("an error that has nothing to do with the key neither opens the panel nor scrolls", async () => {
  const page = setup({ hosts: [home], overrides: { connect: async () => Promise.reject(new Error("Could not connect to Home Remote: the host is down")) } });
  await page.view.ready;
  page.rowButton("Home Remote", "Connect to Home Remote").fire("click");
  await page.settle();
  assert.ok(page.visibleText().includes("Could not connect to Home Remote: the host is down"));
  assert.ok(!page.rowButton("Home Remote", "Pair again").checkVisibility());
  assert.deepEqual(page.keySection().scrolled, []);
});

test("the new-key button asks first, Keep changes nothing, and Make new key makes the key and announces it", async () => {
  const page = setup();
  await page.view.ready;
  const key = page.button("Make a new key");
  key.fire("click");
  assert.ok(page.visibleText().includes(PAIR_AGAIN_ASK));
  assert.ok(!key.checkVisibility());
  assert.equal(page.fake.activeElement, page.button("Make new key"));

  page.button("Keep").fire("click");
  assert.deepEqual(page.calls, []);
  assert.ok(key.checkVisibility());
  assert.equal(page.fake.activeElement, key);

  key.fire("click");
  page.button("Make new key").fire("click");
  await page.settle();
  assert.deepEqual(page.calls, [["pairAgain"]]);
  assert.equal(key.className, "icon");
  assert.equal(page.spoken.at(-1), "Made a new key. Pair it with each remote.");
  assert.equal(page.fake.activeElement, key);
});

test("a failed Make new key shows its sentence and puts focus back on the key button", async () => {
  const page = setup({ overrides: { pairAgain: async () => Promise.reject(new Error("The phone's key could not be made.")) } });
  await page.view.ready;
  page.button("Make a new key").fire("click");
  page.button("Make new key").fire("click");
  await page.settle();
  assert.equal(page.fake.activeElement, page.button("Make a new key"));
  assert.ok(page.visibleText().includes("The phone's key could not be made."));
});

test("arriving with a switch fragment connects that remote at once, as if its Connect were tapped", async () => {
  const page = setup({ hosts: [home, work], fragment: "#switch=bb22" });
  await page.view.ready;
  await page.settle();
  assert.deepEqual(page.calls.filter(([name]) => name === "connect"), [["connect", "bb22"]]);
});

test("a switch fragment that arrives later connects too, and one for a remote that is gone connects nothing", async () => {
  const page = setup({ hosts: [home, work] });
  await page.view.ready;
  page.view.arrived("#switch=aa11");
  page.view.arrived("#switch=zz99");
  await page.settle();
  assert.deepEqual(page.calls.filter(([name]) => name === "connect"), [["connect", "aa11"]]);
});

test("a switch that arrives before the remotes have loaded waits for them and then connects", async () => {
  let release: () => void = () => undefined;
  const page = setup({ hosts: [home, work], overrides: { hosts: () => new Promise((resolve) => (release = () => resolve([home, work]))) } });
  page.view.arrived("#switch=bb22&name=Work%20Remote");
  await page.settle();
  assert.deepEqual(page.calls.filter(([name]) => name === "connect"), []);
  assert.ok(page.visibleText().includes("Connecting to Work Remote"));
  release();
  await page.view.ready;
  await page.settle();
  assert.deepEqual(page.calls.filter(([name]) => name === "connect"), [["connect", "bb22"]]);
});

test("the last switch that arrived before the remotes loaded is the one that connects", async () => {
  let release: () => void = () => undefined;
  const page = setup({ hosts: [home, work], overrides: { hosts: () => new Promise((resolve) => (release = () => resolve([home, work]))) } });
  page.view.arrived("#switch=aa11");
  page.view.arrived("#switch=bb22");
  await page.settle();
  release();
  await page.view.ready;
  await page.settle();
  assert.deepEqual(page.calls.filter(([name]) => name === "connect"), [["connect", "bb22"]]);
});

test("a switch covers the page with the remote's name from the first paint and keeps it while the connect runs", async () => {
  let finish: () => void = () => undefined;
  const page = setup({ hosts: [home, work], fragment: "#switch=bb22&name=Work%20Remote", overrides: { connect: () => new Promise<void>((resolve) => (finish = resolve)) } });
  assert.ok(page.visibleText().includes("Connecting to Work Remote"));
  await page.view.ready;
  await page.settle();
  assert.ok(page.visibleText().includes("Connecting to Work Remote"));
  finish();
  await page.settle();
  assert.ok(page.visibleText().includes("Connecting to Work Remote"));
});

test("a switch that fails lifts the cover and shows the error on the list", async () => {
  const page = setup({ hosts: [home, work], fragment: "#switch=bb22&name=Work%20Remote", overrides: { connect: async () => Promise.reject(new Error("Could not connect to Work Remote: the host is down")) } });
  await page.view.ready;
  await page.settle();
  assert.ok(!page.visibleText().includes("Connecting to Work Remote"));
  assert.ok(page.spoken.at(-1)?.includes("the host is down"));
});

test("a switch for a remote that is gone lifts the cover", async () => {
  const page = setup({ hosts: [home], fragment: "#switch=zz99&name=Gone" });
  assert.ok(page.visibleText().includes("Connecting to Gone"));
  await page.view.ready;
  assert.ok(!page.visibleText().includes("Connecting to Gone"));
});

test("a switch without a name falls back to the saved name once the list is in", async () => {
  const page = setup({ hosts: [home, work] });
  await page.view.ready;
  page.view.arrived("#switch=bb22");
  assert.ok(page.visibleText().includes("Connecting to Work Remote"));
});

test("no web address with a session token ever shows, whatever the flow", async () => {
  const page = setup({ hosts: [home], overrides: { connect: async () => Promise.reject(new Error("Could not connect to Home Remote: the host is down")) } });
  await page.view.ready;
  page.rowButton("Home Remote", "Connect to Home Remote").fire("click");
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

test("an error that arrives wrapped, as on Android, shows the engine's sentence and still points at Pair again", async () => {
  const notAccepted = "The host did not accept this phone's key, so nothing connected. Check the user name in the saved host.";
  const page = setup({ hosts: [home], overrides: { connect: async () => Promise.reject(new Error(WRAP + notAccepted)) } });
  await page.view.ready;
  page.rowButton("Home Remote", "Connect to Home Remote").fire("click");
  await page.settle();
  assert.ok(page.visibleText().includes(notAccepted));
  assert.ok(!page.visibleText().includes("Binding call failed"));
  assert.equal(page.rowButton("Home Remote", "Pair again").className, "has-icon primary");
});

test("the page clears a pairing a reloaded page left open on the phone, once, when it opens", async () => {
  const page = setup({ hosts: [home] });
  await page.view.ready;
  assert.deepEqual(page.cancels, ["cancel"]);
});

test("Pair again says it is connecting once, then shows the number in two groups under the question, with focus on the question", async () => {
  let reveal: (code: string) => void = () => {};
  const page = setup({ hosts: [home], overrides: { pairBegin: (id) => new Promise<string>((resolve) => void ((reveal = resolve), page.calls.push(["pairBegin", id]))) } });
  await page.view.ready;
  page.rowButton("Home Remote", "Edit Home Remote").fire("click");
  const pair = page.rowButton("Home Remote", "Pair again");
  pair.fire("click");
  await page.settle();
  assert.deepEqual(page.calls, [["pairBegin", "aa11"]]);
  assert.ok((pair as TestElement).disabled);
  assert.ok(!page.visibleText().includes(pairingText("Home Remote")));
  assert.deepEqual(page.spoken, [pairingText("Home Remote")]);

  reveal("482913");
  await page.settle();
  assert.ok(page.status("Home Remote").checkVisibility());
  assert.equal(page.fake.activeElement, page.status("Home Remote"));
  assert.deepEqual(
    page.row("Home Remote").find("span").filter((span) => span.getAttribute("aria-hidden") === "true").map((span) => span.textContent),
    ["482", "913"],
  );
  assert.deepEqual(page.spoken, [pairingText("Home Remote"), numberAnnouncement("482913")]);
  assert.ok(page.rowButton("Home Remote", "Same number").checkVisibility());
  assert.ok(page.rowButton("Home Remote", "Different number").checkVisibility());
  assert.ok(!page.visibleText().includes(pairingText("Home Remote")));
});

test("Same number sends match true, says it is waiting once, then shows the remote's outcome once and puts focus on Connect", async () => {
  let finish: (sentence: string) => void = () => {};
  const page = setup({ hosts: [home], overrides: { pairFinish: (match) => new Promise<string>((resolve) => void ((finish = resolve), page.calls.push(["pairFinish", match]))) } });
  await page.view.ready;
  page.rowButton("Home Remote", "Edit Home Remote").fire("click");
  page.rowButton("Home Remote", "Pair again").fire("click");
  await page.settle();
  page.rowButton("Home Remote", "Same number").fire("click");
  await page.settle();
  assert.deepEqual(page.calls, [["pairBegin", "aa11"], ["pairFinish", true]]);
  assert.ok(!page.visibleText().includes(PAIR_WAITING));
  assert.equal(page.spoken.filter((text) => text === PAIR_WAITING).length, 1);
  assert.ok((page.rowButton("Home Remote", "Same number") as TestElement).disabled);

  finish("Added. Tap Connect.");
  await page.settle();
  assert.ok(!page.visibleText().includes("Added. Tap Connect."));
  assert.equal(page.spoken.filter((text) => text === "Added. Tap Connect.").length, 1);
  assert.ok(!page.status("Home Remote").checkVisibility());
  assert.equal(page.fake.activeElement, page.rowButton("Home Remote", "Connect to Home Remote"));
});

test("Different number sends match false, shows the sentence it gets back and gives Pair again back with focus", async () => {
  const page = setup({ hosts: [home] });
  await page.view.ready;
  page.rowButton("Home Remote", "Edit Home Remote").fire("click");
  page.rowButton("Home Remote", "Pair again").fire("click");
  await page.settle();
  page.rowButton("Home Remote", "Different number").fire("click");
  await page.settle();
  assert.deepEqual(page.calls, [["pairBegin", "aa11"], ["pairFinish", false]]);
  assert.ok(page.visibleText().includes("Nothing was added. Pairing stopped."));
  assert.ok(!page.status("Home Remote").checkVisibility());
  const pairAgain = page.rowButton("Home Remote", "Pair again");
  assert.ok(!(pairAgain as TestElement).disabled);
  assert.equal(page.fake.activeElement, pairAgain);
});

const FAILURES = [
  "Could not reach the pairing port on Home Remote. Open Pair a phone on the Mac first. If it is open, the Mac's firewall may be blocking it.",
  "This Mac's user is casey, but you saved it as alex. Fix the saved Mac and pair again.",
  "Pairing is already open. Answer it first.",
];

for (const sentence of FAILURES) {
  test(`a Pair again that fails says "${sentence.slice(0, 40)}" beside the row, announces it once and gives Pair again back with focus`, async () => {
    const page = setup({ hosts: [home], overrides: { pairBegin: async () => Promise.reject(new Error(`${WRAP}${sentence}`)) } });
    await page.view.ready;
    page.rowButton("Home Remote", "Edit Home Remote").fire("click");
    const pair = page.rowButton("Home Remote", "Pair again");
    pair.fire("click");
    await page.settle();
    assert.ok(page.visibleText().includes(sentence));
    assert.deepEqual(page.spoken, [pairingText("Home Remote"), sentence]);
    assert.ok(!(pair as TestElement).disabled);
    assert.equal(pair.className, "has-icon");
    assert.equal(page.fake.activeElement, pair);
    assert.ok(!page.status("Home Remote").checkVisibility());
  });
}

test("a remote that cannot be reached right after it is added stays saved, with the sentence and Pair again ready", async () => {
  const sentence = "Could not reach the pairing port on Studio.";
  const page = setup({ overrides: { pairBegin: async () => Promise.reject(new Error(sentence)) } });
  await page.view.ready;
  page.inputs["add-name"].value = "Studio";
  page.inputs["add-address"].value = "studio.local";
  page.inputs["add-user"].value = "zhad";
  page.form.fire("submit");
  await page.settle();
  assert.ok(page.visibleText().includes(sentence));
  assert.ok(page.rowButton("Studio", "Pair again").checkVisibility());
  assert.equal(page.fake.activeElement, page.rowButton("Studio", "Pair again"));
});

test("a failed answer shows its sentence, hides the number and gives Pair again back", async () => {
  const sentence = "The Mac's pairing window ran out before you answered. Open Pair a phone on the Mac and try again.";
  const page = setup({ hosts: [home], overrides: { pairFinish: async () => Promise.reject(new Error(sentence)) } });
  await page.view.ready;
  page.rowButton("Home Remote", "Edit Home Remote").fire("click");
  page.rowButton("Home Remote", "Pair again").fire("click");
  await page.settle();
  page.rowButton("Home Remote", "Same number").fire("click");
  await page.settle();
  assert.ok(page.visibleText().includes(sentence));
  assert.equal(page.spoken.at(-1), sentence);
  assert.ok(!page.status("Home Remote").checkVisibility());
  assert.equal(page.fake.activeElement, page.rowButton("Home Remote", "Pair again"));
});

test("while one remote is pairing, no other Pair again button can be pressed, and they come back afterwards", async () => {
  const page = setup({ hosts: [home, work] });
  await page.view.ready;
  page.rowButton("Home Remote", "Edit Home Remote").fire("click");
  page.rowButton("Home Remote", "Pair again").fire("click");
  await page.settle();
  assert.ok((page.rowButton("Work Remote", "Pair again") as TestElement).disabled);
  assert.ok((page.button("Add and pair") as TestElement).disabled);
  page.rowButton("Home Remote", "Different number").fire("click");
  await page.settle();
  assert.ok(!(page.rowButton("Work Remote", "Pair again") as TestElement).disabled);
  assert.ok(!(page.button("Add and pair") as TestElement).disabled);
});

test("the fingerprint window is read from the phone and offered as five choices", async () => {
  const page = setup({ window: 3600 });
  await page.view.ready;
  const select = page.root.find("select").find((item) => item.id === "lock-window")! as TestElement & { value: string };
  assert.deepEqual(LOCK_WINDOWS.map((choice) => choice.label), ["Every open", "Every hour", "Every 8 hours", "Every day", "Every week"]);
  assert.equal(select.value, "3600");
});

test("choosing another window sets it at once, with no question and no new key", async () => {
  const page = setup({ window: 28800 });
  await page.view.ready;
  const select = page.root.find("select").find((item) => item.id === "lock-window")! as TestElement & { value: string; disabled: boolean };
  select.value = "0";
  select.fire("change");
  await page.settle();
  assert.deepEqual(page.calls, [["setLockWindow", 0]]);
  assert.equal(select.value, "0");
  assert.ok(!select.disabled);
  assert.ok(!page.visibleText().includes(PAIR_AGAIN_ASK));
});

test("a window the phone could not store goes back to the old choice and shows why", async () => {
  const page = setup({ window: 28800, overrides: { setLockWindow: async () => Promise.reject(new Error("The phone could not save that.")) } });
  await page.view.ready;
  const select = page.root.find("select").find((item) => item.id === "lock-window")! as TestElement & { value: string; disabled: boolean };
  select.value = "604800";
  select.fire("change");
  await page.settle();
  assert.equal(select.value, "28800");
  assert.ok(!select.disabled);
  assert.ok(page.visibleText().includes("The phone could not save that."));
  assert.equal(page.spoken.at(-1), "The phone could not save that.");
});

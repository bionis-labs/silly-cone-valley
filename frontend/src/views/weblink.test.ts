import assert from "node:assert/strict";
import { test } from "node:test";

import { markdownNodes } from "../markdown.ts";
import { installPage } from "../testing/pageenv.ts";
import type { TestElement } from "../testing/testdom.ts";
import { webLinks } from "./weblink.ts";

const page = installPage();
const { region } = page;

const render = (source: string) => {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }) });
  return markdownNodes(source, { link: webLinks }) as unknown as TestElement[];
};
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, unknown> });

test("only an https address with a named host becomes a button, and every other address stays text", () => {
  const [p] = render("[docs](https://pkg.go.dev/net/http) [plain](http://example.org/) [local](https://localhost/x) [ip](https://127.0.0.1/) [js](javascript:void) [data](data:text/html) [mail](mailto:a@b.example)");

  const buttons = p.find("button");
  assert.deepEqual(buttons.map((node) => node.textContent), ["docs"]);
  assert.equal(buttons[0].getAttribute("type"), "button");
  assert.equal(buttons[0].getAttribute("href"), null);
  assert.equal(buttons[0].getAttribute("aria-label"), "docs, opens pkg.go.dev");
  assert.equal(p.find("a").length, 0);
  assert.equal(p.textContent, "docs (https://pkg.go.dev/net/http) plain (http://example.org/) local (https://localhost/x) ip (https://127.0.0.1/) js (javascript:void) data (data:text/html) mail (mailto:a@b.example)");
});

test("a button's name says which host it opens, whatever the model wrote as the label", () => {
  const [p] = render("[**the official docs**](https://pkg.go.dev/net/http) [docs](https://example.org/a?f[x]=1)");

  const [button] = p.find("button");
  assert.equal(p.find("button").length, 1, "an address the engine would refuse gets no button");
  assert.equal(button.textContent, "the official docs");
  assert.equal(button.getAttribute("aria-label"), "the official docs, opens pkg.go.dev");
});

test("an address the engine refuses after all says so in one plain sentence", async () => {
  const [p] = render("[docs](https://pkg.go.dev/net/http)");
  const [button] = p.find("button");
  page.answers["/api/v1/commands"] = () => ({ status: 400, body: { error: { code: "invalid", message: "invalid: url: has a character that is not allowed after the host" } } });

  button.fire("click");
  await page.settle();

  assert.equal(p.find("span").filter((node) => node.getAttribute("role") === "alert")[0].textContent, " That address cannot be opened from here.");
});

test("a click sends the address to the engine's link.open once and says the host was sent", async () => {
  const [p] = render("See [the docs](https://pkg.go.dev/net/http).");
  const [button] = p.find("button");

  button.fire("click");
  button.fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "link.open", payload: { url: "https://pkg.go.dev/net/http" } }]);
  assert.equal(region.textContent, "Sent pkg.go.dev to your browser.");
  assert.equal(button.getAttribute("aria-disabled"), null);
});

test("a failure shows beside the address and goes when the next try works", async () => {
  const [p] = render("[docs](https://pkg.go.dev/net/http)");
  const [button] = p.find("button");
  page.answers["/api/v1/commands"] = () => ({ status: 409, body: { error: { code: "open_unavailable", message: "x" } } });

  button.fire("click");
  await page.settle();

  const [alert] = p.find("span").filter((node) => node.getAttribute("role") === "alert");
  assert.equal(alert.textContent, " The engine could not open your browser. Copy the address and open it there.");
  assert.equal(p.textContent, "docs (https://pkg.go.dev/net/http) The engine could not open your browser. Copy the address and open it there.");

  page.answers["/api/v1/commands"] = () => ({ status: 200, body: { accepted: true, result: {} } });
  button.fire("click");
  await page.settle();

  assert.equal(p.find("span").filter((node) => node.getAttribute("role") === "alert").length, 0);
  assert.equal(region.textContent, "Sent pkg.go.dev to your browser.");
});

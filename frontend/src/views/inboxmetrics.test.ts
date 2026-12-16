import assert from "node:assert/strict";
import { test } from "node:test";

import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountInbox } from "./inbox.ts";

const page = installPage();

const metricsCalls = () => page.calls.filter((call) => call.path === "/api/v1/snapshot/metrics").length;

test("the Inbox reads the metrics when it opens and shows them", async () => {
  page.reset({ "/api/v1/snapshot/metrics": () => ({ status: 200, body: { as_of_seq: 3, cards_opened: 14, cards_decided: 9, active_seconds: 7200, cards_per_agent_hour: 7, median_decision_seconds: 42 } }) });
  const store = new Store();
  const host = new TestElement("section", page.fake);

  const stop = mountInbox(host as unknown as HTMLElement, store);
  await page.settle();

  assert.equal(metricsCalls(), 1);
  assert.ok(host.textContent.includes("14 asked over"), host.textContent);
  assert.ok(host.textContent.includes("9 decided"), host.textContent);
  stop();
});

test("a page with no Inbox open never reads the metrics", async () => {
  page.reset({});
  const store = new Store();

  store.load({ as_of_seq: 1, lane_paused: false, lane: { paused: false, reason: "", resumes_at: null, detail: "" }, runs: [] } as never, null, null);
  await page.settle();

  assert.equal(metricsCalls(), 0);
});

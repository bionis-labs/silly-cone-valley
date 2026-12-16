import assert from "node:assert/strict";
import { test } from "node:test";

import type { ThreadItem } from "./api.ts";
import { announcementOf, dockButtonLabel, dockHidden, isDockShortcut, latestHostSeq, newHostMessages, settledSeen, unreadCount } from "./dockmodel.ts";

const item = (seq: number, kind: ThreadItem["kind"], text = "t") => ({ seq, at: null, run_id: "", message_id: "", text, kind, goal: null, task: null }) as ThreadItem;
const thread = (...items: ThreadItem[]) => ({ persona_id: "celeste", items });

test("only the host's own messages count, by their place in the log", () => {
  const t = thread(item(2, "owner"), item(3, "persona"), item(4, "queued"), item(7, "persona"), item(9, "compaction"));

  assert.equal(latestHostSeq(t), 7);
  assert.equal(unreadCount(t, { persona: "celeste", seq: 0 }), 2);
  assert.equal(unreadCount(t, { persona: "celeste", seq: 3 }), 1);
  assert.equal(unreadCount(t, { persona: "celeste", seq: 7 }), 0);
  assert.deepEqual(newHostMessages(t, 3).map((m) => m.seq), [7]);
});

test("the place is kept until the owner looks, adopted for a new persona, never moved back by a stale thread and reset only by a log that is behind it", () => {
  const t = thread(item(5, "persona"));
  const stale = thread(item(8, "persona"));
  const celeste = (seq: number) => ({ persona: "celeste", seq });

  assert.deepEqual(settledSeen(t, celeste(2), false, 100), celeste(2));
  assert.deepEqual(settledSeen(t, celeste(2), true, 100), celeste(5));
  assert.deepEqual(settledSeen(t, { persona: "", seq: 0 }, false, 100), celeste(5));
  assert.deepEqual(settledSeen(t, { persona: "erlich", seq: 1 }, false, null), celeste(5));
  assert.deepEqual(settledSeen(stale, celeste(10), true, 100), celeste(10), "a tab with an older thread never moves another tab's place back");
  assert.deepEqual(settledSeen(stale, celeste(10), false, 100), celeste(10));
  assert.deepEqual(settledSeen(t, celeste(50), false, null), celeste(50), "with no log head known nothing is reset");
  assert.deepEqual(settledSeen(t, celeste(50), false, 100), celeste(50), "a place the log has passed is a real place, even above the newest host message");
  assert.deepEqual(settledSeen(t, celeste(900), false, 40), celeste(5), "a place beyond the log's head is another data folder");
  assert.deepEqual(settledSeen(thread(), celeste(900), false, 40), celeste(0));
});

test("the dock hides on the host's own thread and where there is no host, and nowhere else", () => {
  assert.equal(dockHidden({ name: "persona", id: "celeste" }, "celeste"), true);
  assert.equal(dockHidden({ name: "persona", id: "jared" }, "celeste"), false);
  assert.equal(dockHidden({ name: "profile", id: "celeste" }, "celeste"), false);
  assert.equal(dockHidden({ name: "floor" }, "celeste"), false);
  assert.equal(dockHidden({ name: "floor" }, ""), true);
});

test("the announcement names the host, gives the first 24 words of the newest message, and says nothing of the text while the pane is closed", () => {
  const words = Array.from({ length: 30 }, (_, i) => `w${i}`).join("  ");

  assert.equal(announcementOf("Celeste", [item(1, "persona", "Short one.")], true), "Celeste says: Short one.");
  assert.equal(announcementOf("Celeste", [item(1, "persona", "a"), item(2, "persona", words)], true).split(" ").length, 2 + 24);
  assert.equal(announcementOf("Celeste", [item(1, "persona", "x")], false), "Celeste sent a message. Open the chat to read it.");
  assert.equal(announcementOf("Celeste", [item(1, "persona"), item(2, "persona")], false), "Celeste sent 2 messages. Open the chat to read them.");
});

test("the button's name carries the unread state in words", () => {
  assert.equal(dockButtonLabel("Celeste", false), "Chat with Celeste");
  assert.equal(dockButtonLabel("Celeste", true), "Chat with Celeste, new messages");
});

test("the shortcut ignores a held key and a key already used", () => {
  const key = { key: "c", ctrlKey: false, metaKey: false, altKey: false, defaultPrevented: false, target: null };

  assert.equal(isDockShortcut(key, true, false), true);
  assert.equal(isDockShortcut({ ...key, repeat: true }, true, false), false);
  assert.equal(isDockShortcut({ ...key, repeat: false }, true, false), true);
});

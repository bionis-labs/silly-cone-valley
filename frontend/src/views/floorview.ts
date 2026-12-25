import { floorOf, type FloorView } from "../floormodel.ts";
import { outsideOf } from "../floorweather.ts";
import type { Pack } from "../pack.ts";
import type { ProgressFacts } from "../progressmodel.ts";
import type { Store } from "../store.ts";

export function floorViewOf(store: Store, pack: Pack, now: number, progress: ProgressFacts = store.progressFacts): FloorView {
  return floorOf({
    roster: store.roster,
    runs: store.runs,
    tasks: store.tasks,
    goals: store.goals ?? [],
    cards: store.openCards,
    tasksWaiting: store.tasksWaiting,
    goalsWaiting: store.goalsWaiting,
    hiresWaiting: store.hiresWaiting,
    suggestionsWaiting: store.suggestionsWaiting,
    notesWaiting: store.notesWaiting,
    redPulls: store.redPulls,
    rooms: store.rooms ?? [],
    roomsWaiting: store.roomsWaiting,
    lane: store.desk?.lane ?? null,
    blockedRuntimes: store.blockedRuntimes,
    pack,
    now,
    done: store.doneMarks,
    activity: store.activityMarks,
    usage: store.usage,
    outside: outsideOf(store.weather),
    effects: store.effectMarks,
    asks: store.asksWaiting,
    confirmations: store.openConfirmations,
    ownerLook: store.ownerLook,
    progress,
    seen: store.needsSeen,
    needsReady: store.needsReady,
  });
}

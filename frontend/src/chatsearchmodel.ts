export type SnippetPart = { text: string; match: boolean };
export type ChatHit = { seq: number; at: string; kind: "chat" | "room"; persona: string; run: string; room: string; role: "owner" | "persona" | "schedule"; snippet: SnippetPart[] };
export type ChatPage = { results: ChatHit[]; next?: string };
export type SearchPhase = "idle" | "looking" | "results" | "none" | "failed";
export type SearchState = { phase: SearchPhase; results: ChatHit[]; next: string; failure: string; busy: boolean };
export type ChatLoader = (q: string, persona: string, before: string) => Promise<ChatPage>;

export const SEARCH_DELAY_MS = 250;

export function chatSearchQuery(q: string, persona: string, before: string): string {
  const params = new URLSearchParams({ q });
  if (persona !== "") params.set("persona", persona);
  if (before !== "") params.set("before", before);
  return `?${params}`;
}

export function whoSaid(hit: ChatHit, nameOf: (id: string) => string): string {
  const speaker = hit.role === "owner" ? "You" : nameOf(hit.persona);
  if (hit.kind === "room") return `${speaker} in a war room`;
  if (hit.role === "schedule") return `A schedule to ${speaker}`;
  return hit.role === "owner" ? `You to ${nameOf(hit.persona)}` : speaker;
}

const steps: [Intl.RelativeTimeFormatUnit, number][] = [["year", 31_536_000], ["month", 2_592_000], ["day", 86_400], ["hour", 3_600], ["minute", 60]];

export function ageAgo(at: string, nowMs: number, locale?: string): string {
  const seconds = Math.max(0, (nowMs - Date.parse(at)) / 1000);
  const words = new Intl.RelativeTimeFormat(locale, { numeric: "auto" });
  const step = steps.find(([, size]) => seconds >= size);
  if (step === undefined) return words.format(0, "second");
  const [unit, size] = step;
  return new Intl.RelativeTimeFormat(locale, { numeric: "always" }).format(-Math.floor(seconds / size), unit);
}

export type Asked = { q: string; persona: string; state: SearchState };

export function createSearcher(load: ChatLoader, changed: (state: SearchState) => void, from?: Asked) {
  const idle: SearchState = { phase: "idle", results: [], next: "", failure: "", busy: false };
  let state = from?.state ?? idle;
  let q = from?.q ?? "";
  let persona = from?.persona ?? "";
  let generation = 0;
  let pending: "first" | "more" | null = null;
  let running = false;

  const show = (next: Partial<SearchState>) => {
    state = { ...state, ...next };
    changed(state);
  };

  async function drain() {
    if (running) return;
    running = true;
    while (pending !== null) {
      const kind = pending;
      const asked = generation;
      pending = null;
      try {
        const page = await load(q, persona, kind === "more" ? state.next : "");
        if (asked !== generation) continue;
        const results = kind === "more" ? [...state.results, ...page.results] : page.results;
        show({ phase: results.length > 0 ? "results" : "none", results, next: page.next ?? "", failure: "", busy: false });
      } catch (error) {
        if (asked !== generation) continue;
        const failure = error instanceof Error ? error.message : String(error);
        show({ phase: kind === "more" ? "results" : "failed", failure, busy: false });
      }
    }
    running = false;
  }

  return {
    get state() {
      return state;
    },
    get asked(): Asked {
      return { q, persona, state };
    },
    want(nextQ: string, nextPersona: string): boolean {
      if (nextQ.trim() === q.trim() && nextPersona === persona) return false;
      q = nextQ;
      persona = nextPersona;
      generation += 1;
      pending = null;
      show(q.trim() === "" ? idle : { phase: state.phase === "results" ? "results" : "looking", failure: "", busy: true });
      return true;
    },
    ask() {
      if (q.trim() === "") return;
      const retryMore = state.phase === "results" && state.failure !== "" && state.next !== "";
      pending = retryMore ? "more" : "first";
      show({ failure: "", busy: true, phase: state.phase === "results" ? "results" : "looking" });
      void drain();
    },
    more() {
      if (state.busy || state.next === "") return;
      pending = "more";
      show({ busy: true, failure: "" });
      void drain();
    },
  };
}

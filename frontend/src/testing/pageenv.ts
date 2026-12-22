import { installDocument, TestElement } from "./testdom.ts";

export type Call = { path: string; method: string; body: string; key: string };
type Answer = { status: number; body: unknown };

export function installPage() {
  const fake = installDocument();
  const region = new TestElement("div", fake);
  const body = new TestElement("body", fake);
  const documentListeners = new Map<string, Set<(event: unknown) => void>>();
  const windowListeners = new Map<string, Set<(event: unknown) => void>>();
  const registry = (map: Map<string, Set<(event: unknown) => void>>) => ({
    addEventListener: (type: string, listener: (event: unknown) => void) => map.set(type, (map.get(type) ?? new Set()).add(listener)),
    removeEventListener: (type: string, listener: (event: unknown) => void) => void map.get(type)?.delete(listener),
  });
  Object.assign(fake, {
    body,
    getElementById: (id: string) => (id === "announce" ? region : body.byId(id)),
    querySelector: (selector: string) => body.querySelector(selector),
    querySelectorAll: (selector: string) => body.querySelectorAll(selector),
    ...registry(documentListeners),
  });
  const page = {
    fake,
    region,
    body,
    calls: [] as Call[],
    answers: {} as Record<string, () => Answer>,
    copied: [] as string[],
    clipboardFails: false,
    documentListeners,
    windowListeners,
    listeners: (map: Map<string, Set<(event: unknown) => void>>, type: string) => map.get(type)?.size ?? 0,
    fireWindow(type: string) {
      const event = { type, defaultPrevented: false, returnValue: undefined as unknown, preventDefault: () => void (event.defaultPrevented = true) };
      for (const listener of windowListeners.get(type) ?? []) listener(event);
      return event;
    },
    clickAnywhere(target: unknown, init: Record<string, unknown> = {}) {
      const event = { type: "click", defaultPrevented: false, button: 0, metaKey: false, ctrlKey: false, shiftKey: false, altKey: false, target, preventDefault: () => void (event.defaultPrevented = true), ...init };
      for (const listener of documentListeners.get("click") ?? []) listener(event);
      return event;
    },
    reset(answers: Record<string, () => Answer>) {
      page.calls = [];
      page.copied = [];
      page.clipboardFails = false;
      documentListeners.clear();
      windowListeners.clear();
      page.intervals = [];
      (globalThis as unknown as { window: { location: { replaced: string[] } } }).window.location.replaced = [];
      page.gate = null;
      page.gatePath = "/api/v1/commands";
      page.answers = answers;
      region.textContent = "";
      body.replaceChildren();
    },
    intervals: [] as (() => void)[],
    gate: null as Promise<void> | null,
    gatePath: "/api/v1/commands",
    commands: () => page.calls.filter((call) => call.path === "/api/v1/commands"),
    async refresh() {
      for (const run of page.intervals) run();
      await page.settle();
    },
    async settle() {
      for (let i = 0; i < 6; i++) await new Promise((resolve) => setTimeout(resolve, 1));
    },
  };
  (globalThis as { window?: unknown }).window = {
    setTimeout: (run: () => void, delay: number) => setTimeout(run, Math.min(delay, 5)),
    clearTimeout,
    setInterval: (run: () => void) => page.intervals.push(run),
    clearInterval: () => {},
    scrollTo: () => {},
    innerWidth: 1280,
    innerHeight: 800,
    ...registry(windowListeners),
    location: {
      hash: "",
      replaced: [] as string[],
      replace(href: string) {
        this.replaced.push(href);
        this.hash = href;
      },
    },
  };
  Object.defineProperty(globalThis, "navigator", {
    configurable: true,
    value: {
      clipboard: {
        writeText: async (text: string) => {
          if (page.clipboardFails) throw new Error("denied");
          page.copied.push(text);
        },
      },
    },
  });
  (globalThis as { fetch?: unknown }).fetch = async (path: string, init?: { method?: string; body?: string; headers?: Record<string, string> }) => {
    page.calls.push({ path, method: init?.method ?? "GET", body: init?.body ?? "", key: init?.headers?.["Idempotency-Key"] ?? "" });
    if (path.startsWith(page.gatePath) && page.gate) await page.gate;
    const answer = Object.entries(page.answers).find(([prefix]) => path.startsWith(prefix))?.[1]() ?? { status: 404, body: { error: { code: "not_found", message: "no" } } };
    return { ok: answer.status < 400, status: answer.status, json: async () => answer.body, text: async () => (typeof answer.body === "string" ? answer.body : JSON.stringify(answer.body)) };
  };
  return page;
}

export function holdAnswer(match: string): () => Promise<void> {
  const real = globalThis.fetch;
  let release = () => {};
  globalThis.fetch = async (input, init) => {
    if (!String(input).includes(match)) return real(input, init);
    globalThis.fetch = real;
    const answer = await real(input, init);
    await new Promise<void>((resolve) => (release = resolve));
    return answer;
  };
  return async () => {
    release();
    for (let i = 0; i < 6; i++) await new Promise((resolve) => setTimeout(resolve, 1));
  };
}

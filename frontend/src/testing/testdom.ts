export class TextNode {
  readonly data: string;

  constructor(data: string) {
    this.data = data;
  }
}

type Child = TestElement | TextNode;

export type FakeEvent = { type: string; defaultPrevented: boolean; propagationStopped: boolean; preventDefault: () => void; stopPropagation: () => void; target?: unknown; [key: string]: unknown };

export type Owner = { activeElement: TestElement | null; sizeOf?: (element: TestElement) => { width: number; height: number } };

const focusableTags = new Set(["button", "input", "textarea", "select"]);

function styleRecord(): Record<string, string> & { setProperty: (name: string, value: string) => void } {
  const style: Record<string, string> = {};
  Object.defineProperty(style, "setProperty", { value: (name: string, value: string) => void (style[name] = value) });
  return style as Record<string, string> & { setProperty: (name: string, value: string) => void };
}

export class TestElement {
  className = "";
  value = "";
  selectedIndex = 0;
  disabled = false;
  readonly dataset: Record<string, string> = {};
  readonly style: Record<string, string> & { setProperty: (name: string, value: string) => void } = styleRecord();
  width = 0;
  height = 0;
  readonly attributes = new Map<string, string>();
  children: Child[] = [];
  parent: TestElement | null = null;
  private cut = false;
  cuts = 0;
  readonly tag: string;
  private readonly owner: Owner;

  constructor(tag: string, owner: Owner) {
    this.tag = tag;
    this.owner = owner;
    Object.defineProperties(this, { parent: { enumerable: false }, owner: { enumerable: false } });
  }

  get id(): string {
    return this.attributes.get("id") ?? "";
  }

  get localName(): string {
    return this.tag;
  }

  get parentElement(): TestElement | null {
    return this.parent;
  }

  get nextElementSibling(): TestElement | null {
    const siblings = this.parent?.children.filter((child) => child instanceof TestElement) ?? [];
    const at = siblings.indexOf(this);
    return at < 0 ? null : (siblings[at + 1] ?? null);
  }

  get firstElementChild(): TestElement | null {
    return this.children.find((child) => child instanceof TestElement) ?? null;
  }

  get hidden(): boolean {
    return this.attributes.has("hidden");
  }

  set hidden(on: boolean) {
    if (on) this.attributes.set("hidden", "");
    else this.attributes.delete("hidden");
  }

  setAttribute(name: string, value: string) {
    this.attributes.set(name, value);
    if (name === "disabled") this.disabled = true;
  }

  removeAttribute(name: string) {
    this.attributes.delete(name);
    if (name === "disabled") this.disabled = false;
  }

  getAttribute(name: string): string | null {
    return this.attributes.get(name) ?? null;
  }

  readonly listeners = new Map<string, ((event: FakeEvent) => void)[]>();

  addEventListener(type: string, listener: (event: FakeEvent) => void) {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), listener]);
  }

  fire(type: string, init: Record<string, unknown> = {}): FakeEvent {
    const event: FakeEvent = { type, defaultPrevented: false, propagationStopped: false, target: this, detail: 0, preventDefault: () => void (event.defaultPrevented = true), stopPropagation: () => void (event.propagationStopped = true), ...init };
    for (const listener of this.listeners.get(type) ?? []) listener(event);
    return event;
  }

  dispatchEvent(event: { type: string }): boolean {
    return !this.fire(event.type).defaultPrevented;
  }

  box = { x: 0, y: 0, width: 0, height: 0 };

  getBoundingClientRect() {
    const { x, y, width, height } = this.box;
    return { x, y, width, height, left: x, top: y, right: x + width, bottom: y + height };
  }

  get offsetWidth(): number {
    return this.owner.sizeOf?.(this).width ?? 0;
  }

  get offsetHeight(): number {
    return this.owner.sizeOf?.(this).height ?? 0;
  }

  append(...nodes: (Child | string)[]) {
    const added = nodes.map((node) => (typeof node === "string" ? new TextNode(node) : node));
    for (const node of added)
      if (node instanceof TestElement) {
        node.remove();
        node.parent = this;
        node.cut = false;
      }
    this.children.push(...added);
  }

  insertBefore(node: TestElement, next: Child | null) {
    node.remove();
    node.parent = this;
    node.cut = false;
    this.children.splice(next === null ? this.children.length : this.children.indexOf(next), 0, node);
  }

  prepend(...nodes: (Child | string)[]) {
    const before = this.children;
    this.children = [];
    this.append(...nodes);
    this.children.push(...before);
  }

  remove() {
    const parent = this.parent;
    if (parent === null) return;
    parent.children = parent.children.filter((child) => child !== this);
    this.parent = null;
    this.cut = true;
    this.cuts += 1;
    if (this.contains(this.owner.activeElement)) this.owner.activeElement = null;
  }

  replaceWith(next: TestElement) {
    const parent = this.parent;
    if (parent === null) return;
    parent.children = parent.children.map((child) => (child === this ? next : child));
    next.parent = parent;
    next.cut = false;
    this.parent = null;
    this.cut = true;
    this.cuts += 1;
    if (this.contains(this.owner.activeElement)) this.owner.activeElement = null;
  }

  replaceChildren(...nodes: (Child | string)[]) {
    const focused = this.owner.activeElement;
    const removed = this.children.some((child) => child instanceof TestElement && child.contains(focused));
    for (const child of this.children)
      if (child instanceof TestElement) {
        child.parent = null;
        child.cut = true;
        child.cuts += 1;
      }
    this.children = [];
    this.append(...nodes);
    if (removed) this.owner.activeElement = null;
  }

  checkVisibility(): boolean {
    return this.isConnected && !this.hidden && (this.parent === null || this.parent.checkVisibility());
  }

  closest(selector: string): TestElement | null {
    if (selector !== "[hidden]") throw new Error(`the test document only finds [hidden], got ${selector}`);
    return this.hidden ? this : (this.parent?.closest(selector) ?? null);
  }

  contains(node: TestElement | null): boolean {
    return node !== null && (node === this || this.children.some((child) => child instanceof TestElement && child.contains(node)));
  }

  querySelectorAll(selector = ""): TestElement[] {
    const attribute = /^\[([a-z-]+)\]$/.exec(selector);
    if (attribute !== null) return this.find("*").filter((node) => node !== this && node.getAttribute(attribute[1]) !== null);
    const links = this.find("a").filter((link) => link.getAttribute("href") !== null);
    const groups = selector.includes('[role="group"]') ? this.find("div").filter((group) => group.getAttribute("role") === "group" && group.getAttribute("tabindex") === "-1") : [];
    return [...links, ...[...focusableTags].flatMap((tag) => this.find(tag)), ...groups];
  }

  querySelector(selector: string): TestElement | null {
    if (/^[a-z][a-z0-9]*$/.test(selector)) return this.find(selector)[0] ?? null;
    if (selector.startsWith(".")) return this.find("*").find((node) => node.className.split(" ").includes(selector.slice(1))) ?? null;
    if (!selector.startsWith("#")) throw new Error(`the test document only finds an id or a tag, got ${selector}`);
    return this.byId(selector.slice(1));
  }

  byId(id: string): TestElement | null {
    if (this.id === id) return this;
    for (const child of this.children) {
      const found = child instanceof TestElement ? child.byId(id) : null;
      if (found) return found;
    }
    return null;
  }

  readonly scrolled: unknown[] = [];

  scrollIntoView(options: unknown) {
    this.scrolled.push(options);
  }

  readonly captures = new Set<number>();

  get isConnected(): boolean {
    return !this.cut && (this.parent === null || this.parent.isConnected);
  }

  setPointerCapture(pointerId: number) {
    if (!this.isConnected) throw new Error("InvalidStateError: the element is not connected");
    this.captures.add(pointerId);
  }

  releasePointerCapture(pointerId: number) {
    this.captures.delete(pointerId);
  }

  hasPointerCapture(pointerId: number): boolean {
    return this.captures.has(pointerId);
  }

  click() {
    if (!this.disabled) this.fire("click");
  }

  readonly focusOptions: unknown[] = [];

  focus(options?: unknown) {
    if (this.disabled) return;
    this.focusOptions.push(options);
    this.owner.activeElement = this;
    this.fire("focus");
  }

  get open(): boolean {
    return this.attributes.has("open");
  }

  showModal() {
    this.attributes.set("open", "");
  }

  close() {
    this.attributes.delete("open");
    this.fire("close");
  }

  set innerHTML(_markup: string) {
    throw new Error("innerHTML was written");
  }

  set outerHTML(_markup: string) {
    throw new Error("outerHTML was written");
  }

  get textContent(): string {
    return this.children.map((child) => (child instanceof TextNode ? child.data : child.textContent)).join("");
  }

  set textContent(text: string) {
    this.children = text === "" ? [] : [new TextNode(text)];
  }

  find(tag: string): TestElement[] {
    const below = this.children.flatMap((child) => (child instanceof TestElement ? child.find(tag) : []));
    return this.tag === tag || tag === "*" ? [this, ...below] : below;
  }

  textNodes(): string[] {
    return this.children.flatMap((child) => (child instanceof TextNode ? [child.data] : child.textNodes()));
  }

  directText(): string[] {
    return this.children.flatMap((child) => (child instanceof TextNode ? [child.data] : []));
  }
}

export function installPopovers() {
  const shown = new WeakSet<TestElement>();
  Object.assign(TestElement.prototype, {
    showPopover(this: TestElement) {
      if (!this.attributes.has("popover")) throw new Error("NotSupportedError: the element has no popover attribute");
      if (!this.isConnected) throw new Error("InvalidStateError: the element is not connected");
      shown.add(this);
    },
    hidePopover(this: TestElement) {
      shown.delete(this);
    },
    matches(this: TestElement, selector: string) {
      if (selector !== ":popover-open") throw new Error(`the test document only matches :popover-open, got ${selector}`);
      return shown.has(this) && this.isConnected;
    },
  });
}

export function installDocument() {
  const fake: Owner & { createElement: (tag: string) => TestElement; createElementNS: (namespace: string, tag: string) => TestElement; getElementById: () => null } = {
    activeElement: null,
    createElement: (tag: string) => new TestElement(tag, fake),
    createElementNS: (_namespace: string, tag: string) => new TestElement(tag, fake),
    getElementById: () => null,
  };
  (globalThis as { document?: unknown }).document = fake;
  return fake;
}

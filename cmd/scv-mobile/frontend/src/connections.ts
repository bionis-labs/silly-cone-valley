import type { Api, Host } from "./api.ts";

export const PORT_FAULT = "Port must be a number from 1 to 65535.";
export const CONFIRM_IT_IS_YOU = "Confirm it's you.";
export const COPY_FAULT = "Copy failed. Select the key and copy it by hand.";
export const KEY_NOT_ACCEPTED = "The host did not accept this phone's key";
export const KEY_INVALIDATED = "The phone's fingerprints or face unlock changed";
export const UNLOCK_CHANGED = "Your fingerprints or face unlock changed, so the old key no longer works.";
export const ADD_KEY_FIRST = "Your Mac may not have this phone's key. Show the key below and check that it is added in Settings, Phone.";
export const SEE_PAIR = "See Pair this phone below.";
export const PAIR_STEPS = "On your Mac, open Silly-Cone Valley, go to Settings, Phone, paste this key and choose Add this phone.";
export const PAIR_AGAIN_ASK = "Make a new key for this phone? Your Mac will need the new key before this phone can connect again.";

export const PAIR_HEADING = "Does your Mac show the same number?";
export const PAIR_WAITING = "Waiting for your Mac. Choose It matches there, then allow the card.";

export const pairingText = (name: string): string => `Connecting to ${name} to pair.`;

export const groupCode = (code: string): string[] => (/^\d{6}$/.test(code) ? [code.slice(0, 3), code.slice(3)] : [code]);

export const numberAnnouncement = (code: string): string => `The number is ${groupCode(code).map((group) => [...group].join(" ")).join(", ")}. ${PAIR_HEADING}`;

export type Repair = "add-key" | "new-key" | null;

export function parsePort(text: string): number | null {
  const trimmed = text.trim();
  if (!/^\d{1,5}$/.test(trimmed)) return null;
  const port = Number(trimmed);
  return port >= 1 && port <= 65535 ? port : null;
}

export const addressLine = (host: Host): string => `${host.user}@${host.address}`;

export const keyNote = (host: Host): string => (host.pinned ? "Host key saved" : "Host key not saved yet");

export const removeAsk = (host: Host): string => `Remove ${host.name}? Its saved host key is forgotten.`;

export const droppedText = (name: string): string => `The connection to ${name} dropped. Connect again to continue.`;

export function repairFor(sentence: string): Repair {
  if (sentence.startsWith(KEY_NOT_ACCEPTED)) return "add-key";
  if (sentence.startsWith(KEY_INVALIDATED)) return "new-key";
  return null;
}

export function droppedId(fragment: string): string | null {
  const id = /^#dropped=(.+)$/.exec(fragment)?.[1];
  if (id === undefined) return null;
  try {
    return decodeURIComponent(id);
  } catch {
    return null;
  }
}

const WAILS_WRAPPERS = ["Binding call failed: ", "Bound method returned an error: ", "failed to call binding: "];

export function unwrapped(message: string): string {
  let text = message;
  for (const prefix of WAILS_WRAPPERS) if (text.startsWith(prefix)) text = text.slice(prefix.length);
  return text;
}

export const sentenceOf = (error: unknown): string => unwrapped(error instanceof Error ? error.message : String(error));

type Props = Record<string, string | boolean | EventListener | undefined>;

function h<K extends keyof HTMLElementTagNameMap>(tag: K, props: Props = {}, ...children: (Node | string | undefined)[]): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag);
  for (const [name, value] of Object.entries(props)) {
    if (value === undefined || value === false) continue;
    if (name === "class") node.className = String(value);
    else if (typeof value === "function") node.addEventListener(name.slice(2), value);
    else node.setAttribute(name, value === true ? "" : value);
  }
  node.append(...children.filter((child) => child !== undefined));
  return node;
}

export type Deps = {
  root: HTMLElement;
  region: HTMLElement;
  api: Api;
  copy: (text: string) => Promise<void>;
  fragment: string;
};

export type Connections = { ready: Promise<void>; dropped: (fragment: string) => void };

export function mountConnections({ root, region, api, copy, fragment }: Deps): Connections {
  const known = new Map<string, Host>();
  const connectButtons = new Map<string, HTMLButtonElement>();
  const pairButtons = new Map<string, HTMLButtonElement>();

  const announce = (text: string) => {
    region.textContent = "";
    region.textContent = text;
  };

  const banner = h("p", { class: "banner", hidden: true });
  const hostsHeading = h("h2", { id: "hosts-heading", tabindex: "-1" }, "Saved Macs");
  const hostsError = h("p", { class: "note", hidden: true });
  const empty = h("p", { class: "hint", hidden: true }, "No Macs saved yet. Add one below.");
  const list = h("ul", { class: "cards", "aria-labelledby": "hosts-heading" });

  function lockPairs(activeId: string | null) {
    for (const button of pairButtons.values()) button.disabled = activeId !== null;
  }

  function setNote(note: HTMLElement, text: string) {
    note.textContent = text;
    note.hidden = text === "";
  }

  function refreshEmpty() {
    empty.hidden = known.size > 0;
  }

  function hostCard(host: Host): HTMLElement {
    const note = h("p", { class: "note", hidden: true });
    const seePair = h("p", { class: "note", hidden: true }, SEE_PAIR);
    const connect = h("button", { type: "button", "data-kind": "primary", "aria-label": `Connect to ${host.name}` }, "Connect");
    const pairHost = h("button", { type: "button", "data-kind": "secondary", "aria-label": `Pair with ${host.name}` }, "Pair");
    const remove = h("button", { type: "button", "data-kind": "quiet", "aria-label": `Remove ${host.name}` }, "Remove");
    const actions = h("div", { class: "actions" }, connect, pairHost, remove);
    const confirmRemove = h("button", { type: "button", "data-kind": "danger", "aria-label": `Remove ${host.name}` }, "Remove");
    const keep = h("button", { type: "button", "data-kind": "quiet" }, "Keep");
    const ask = h("p", {}, removeAsk(host));
    const confirm = h("div", { class: "confirm", hidden: true }, ask, h("div", { class: "actions" }, confirmRemove, keep));
    const keyHint = h("p", { class: "hint" }, keyNote(host));
    const pairHeading = h("h4", { tabindex: "-1" }, PAIR_HEADING);
    const codeLine = h("p", { class: "pair-code" });
    const same = h("button", { type: "button", "data-kind": "primary" }, "Same number");
    const different = h("button", { type: "button", "data-kind": "secondary" }, "Different number");
    const pairing = h("div", { class: "pairing", hidden: true }, pairHeading, codeLine, h("div", { class: "actions" }, same, different));
    const card = h(
      "li",
      { class: "card", "data-host-id": host.id },
      h("h3", {}, host.name),
      h("p", { class: "address" }, addressLine(host)),
      keyHint,
      actions,
      confirm,
      pairing,
      note,
      seePair,
    );

    const setBusy = (busy: boolean) => {
      connect.disabled = busy;
      remove.disabled = busy;
    };

    const endPairing = (sentence: string) => {
      pairing.hidden = true;
      same.disabled = false;
      different.disabled = false;
      setNote(note, sentence);
      announce(sentence);
      setBusy(false);
      lockPairs(null);
      pairHost.focus();
    };

    const showCode = (code: string) => {
      codeLine.replaceChildren(
        ...groupCode(code).map((group) => h("span", { "aria-hidden": "true" }, group)),
        h("span", { class: "visually-hidden" }, [...code].join(" ")),
      );
      pairing.hidden = false;
      setNote(note, "");
      announce(numberAnnouncement(code));
      pairHeading.focus();
    };

    const refreshKeyNote = async () => {
      const fresh = (await api.hosts().catch(() => [] as Host[])).find((item) => item.id === host.id);
      if (fresh === undefined) return;
      known.set(host.id, fresh);
      keyHint.textContent = keyNote(fresh);
    };

    pairHost.addEventListener("click", async () => {
      setBusy(true);
      lockPairs(host.id);
      seePair.hidden = true;
      setNote(note, pairingText(host.name));
      announce(pairingText(host.name));
      let code: string;
      try {
        code = await api.pairBegin(host.id);
      } catch (error) {
        endPairing(sentenceOf(error));
        return;
      }
      showCode(code);
    });

    const answer = async (match: boolean) => {
      same.disabled = true;
      different.disabled = true;
      if (match) {
        setNote(note, PAIR_WAITING);
        announce(PAIR_WAITING);
      }
      let sentence: string;
      try {
        sentence = await api.pairFinish(match);
      } catch (error) {
        endPairing(sentenceOf(error));
        return;
      }
      await refreshKeyNote();
      endPairing(sentence);
    };
    same.addEventListener("click", () => void answer(true));
    different.addEventListener("click", () => void answer(false));

    connect.addEventListener("click", async () => {
      setBusy(true);
      seePair.hidden = true;
      setNote(note, CONFIRM_IT_IS_YOU);
      announce(CONFIRM_IT_IS_YOU);
      try {
        await api.connect(host.id);
      } catch (error) {
        const sentence = sentenceOf(error);
        setNote(note, sentence);
        announce(sentence);
        setBusy(false);
        connect.focus();
        const repair = repairFor(sentence);
        seePair.hidden = repair === null;
        showRepair(repair);
        if (repair !== null) pair.scrollIntoView({ block: "nearest", behavior: "auto" });
      }
    });

    const closeConfirm = () => {
      confirm.hidden = true;
      actions.hidden = false;
    };
    remove.addEventListener("click", () => {
      setNote(note, "");
      actions.hidden = true;
      confirm.hidden = false;
      confirmRemove.focus();
    });
    keep.addEventListener("click", () => {
      closeConfirm();
      remove.focus();
    });
    confirmRemove.addEventListener("click", async () => {
      confirmRemove.disabled = true;
      try {
        await api.removeHost(host.id);
      } catch (error) {
        const sentence = sentenceOf(error);
        confirmRemove.disabled = false;
        closeConfirm();
        setNote(note, sentence);
        announce(sentence);
        remove.focus();
        return;
      }
      known.delete(host.id);
      connectButtons.delete(host.id);
      pairButtons.delete(host.id);
      card.remove();
      refreshEmpty();
      announce(`Removed ${host.name}.`);
      hostsHeading.focus();
    });

    connectButtons.set(host.id, connect);
    pairButtons.set(host.id, pairHost);
    return card;
  }

  function addCard(host: Host): HTMLElement {
    known.set(host.id, host);
    const card = hostCard(host);
    list.append(card);
    refreshEmpty();
    return card;
  }

  const nameField = h("input", { id: "add-name", name: "name", type: "text", autocomplete: "off", autocapitalize: "none", spellcheck: "false", maxlength: "40" });
  const addressField = h("input", { id: "add-address", name: "address", type: "text", autocomplete: "off", autocapitalize: "none", spellcheck: "false", inputmode: "url" });
  const portField = h("input", { id: "add-port", name: "port", type: "text", autocomplete: "off", inputmode: "numeric" });
  const userField = h("input", { id: "add-user", name: "user", type: "text", autocomplete: "off", autocapitalize: "none", spellcheck: "false" });
  portField.value = "22";
  const portError = h("p", { class: "field-error", id: "add-port-error", hidden: true });
  const formError = h("p", { class: "note", hidden: true });
  const addButton = h("button", { type: "submit", "data-kind": "primary" }, "Add this Mac");
  const field = (label: string, id: string, input: HTMLElement, extra?: HTMLElement) => h("div", { class: "field" }, h("label", { for: id }, label), input, extra);
  const form = h(
    "form",
    { novalidate: true },
    field("Name", "add-name", nameField),
    field("Address (host name or IP)", "add-address", addressField),
    field("Port", "add-port", portField, portError),
    field("User", "add-user", userField),
    addButton,
    formError,
  );

  function portProblem(text: string) {
    portError.textContent = text;
    portError.hidden = text === "";
    if (text === "") {
      portField.removeAttribute("aria-invalid");
      portField.removeAttribute("aria-describedby");
    } else {
      portField.setAttribute("aria-invalid", "true");
      portField.setAttribute("aria-describedby", "add-port-error");
    }
  }

  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    setNote(formError, "");
    const port = parsePort(portField.value);
    if (port === null) {
      portProblem(PORT_FAULT);
      portField.focus();
      return;
    }
    portProblem("");
    addButton.disabled = true;
    try {
      const added = await api.addHost(nameField.value.trim(), addressField.value.trim(), port, userField.value.trim());
      addCard(added);
      nameField.value = "";
      addressField.value = "";
      portField.value = "22";
      userField.value = "";
      announce(`Added ${added.name}.`);
      connectButtons.get(added.id)?.focus();
    } catch (error) {
      const sentence = sentenceOf(error);
      setNote(formError, sentence);
      announce(sentence);
      addButton.disabled = false;
      addButton.focus();
      return;
    }
    addButton.disabled = false;
  });

  const pairNote = h("p", { class: "note", hidden: true });
  const attention = h("p", { class: "attention", hidden: true });
  const keyLine = h("code", { class: "key" });
  const copyButton = h("button", { type: "button", "data-kind": "primary" }, "Copy");
  const copyNote = h("p", { class: "note", hidden: true });
  const keyArea = h("div", { class: "key-area", hidden: true }, keyLine, h("div", { class: "actions" }, copyButton), copyNote, h("p", {}, PAIR_STEPS));
  const showKey = h("button", { type: "button", "data-kind": "secondary" }, "Show this phone's key");
  const pairAgain = h("button", { type: "button", "data-kind": "secondary" }, "Pair again");
  const makeKey = h("button", { type: "button", "data-kind": "danger" }, "Make new key");
  const keepKey = h("button", { type: "button", "data-kind": "quiet" }, "Keep");
  const pairConfirm = h("div", { class: "confirm", hidden: true }, h("p", {}, PAIR_AGAIN_ASK), h("div", { class: "actions" }, makeKey, keepKey));
  const pairActions = h("div", { class: "actions" }, showKey, pairAgain);
  const pair = h(
    "section",
    { class: "panel", id: "pair", "aria-labelledby": "pair-heading" },
    h("h2", { id: "pair-heading" }, "Pair this phone"),
    h("p", { class: "hint" }, "Your Mac accepts this phone only after you add its key there."),
    attention,
    pairActions,
    pairConfirm,
    keyArea,
    pairNote,
  );

  function showRepair(repair: Repair) {
    if (repair === null) return;
    setNote(attention, repair === "new-key" ? UNLOCK_CHANGED : ADD_KEY_FIRST);
    pair.setAttribute("data-attention", "true");
    pairAgain.setAttribute("data-kind", repair === "new-key" ? "primary" : "secondary");
    showKey.setAttribute("data-kind", repair === "add-key" ? "primary" : "secondary");
  }

  function showKeyLine(line: string) {
    keyLine.textContent = line;
    keyArea.hidden = false;
    setNote(copyNote, "");
  }

  showKey.addEventListener("click", async () => {
    showKey.disabled = true;
    setNote(pairNote, "");
    try {
      showKeyLine(await api.pairingKey());
      copyButton.focus();
    } catch (error) {
      const sentence = sentenceOf(error);
      setNote(pairNote, sentence);
      announce(sentence);
      showKey.disabled = false;
      showKey.focus();
      return;
    }
    showKey.disabled = false;
  });

  copyButton.addEventListener("click", async () => {
    try {
      await copy(keyLine.textContent ?? "");
      setNote(copyNote, "Copied.");
      announce("Copied the key.");
    } catch {
      setNote(copyNote, COPY_FAULT);
      announce(COPY_FAULT);
    }
  });

  pairAgain.addEventListener("click", () => {
    setNote(pairNote, "");
    pairActions.hidden = true;
    pairConfirm.hidden = false;
    makeKey.focus();
  });
  keepKey.addEventListener("click", () => {
    pairConfirm.hidden = true;
    pairActions.hidden = false;
    pairAgain.focus();
  });
  makeKey.addEventListener("click", async () => {
    makeKey.disabled = true;
    try {
      await api.pairAgain();
      showKeyLine(await api.pairingKey());
      pair.removeAttribute("data-attention");
      setNote(attention, "");
      pairAgain.setAttribute("data-kind", "secondary");
      showKey.setAttribute("data-kind", "secondary");
      pairConfirm.hidden = true;
      pairActions.hidden = false;
      announce("Made a new key. Add it on your Mac.");
      copyButton.focus();
    } catch (error) {
      const sentence = sentenceOf(error);
      pairConfirm.hidden = true;
      pairActions.hidden = false;
      setNote(pairNote, sentence);
      announce(sentence);
      pairAgain.focus();
    }
    makeKey.disabled = false;
  });

  function dropped(next: string) {
    const id = droppedId(next);
    if (id === null) return;
    const host = known.get(id);
    const text = droppedText(host?.name ?? "your Mac");
    banner.textContent = text;
    banner.hidden = false;
    announce(text);
    connectButtons.get(id)?.focus();
  }

  root.append(
    h("header", {}, h("h1", {}, "Silly-Cone Valley on your Mac"), h("p", { class: "lead" }, "Connect to a Mac you own.")),
    banner,
    h("section", { class: "panel", "aria-labelledby": "hosts-heading" }, hostsHeading, empty, hostsError, list),
    h("section", { class: "panel", "aria-labelledby": "add-heading" }, h("h2", { id: "add-heading" }, "Add a Mac"), form),
    pair,
  );

  async function load() {
    await api.pairCancel().catch(() => undefined);
    try {
      for (const host of await api.hosts()) addCard(host);
      refreshEmpty();
    } catch (error) {
      const sentence = sentenceOf(error);
      setNote(hostsError, sentence);
      announce(sentence);
    }
    dropped(fragment);
    if (await api.keyInvalidated().catch(() => false)) showRepair("new-key");
  }

  return { ready: load(), dropped };
}

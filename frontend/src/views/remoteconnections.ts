import { h, iconButton } from "../dom.ts";
import { pixelIcon } from "../pixelsvg.ts";

export type Host = { id: string; name: string; address: string; user: string; pinned: boolean };

export interface Api {
  hosts(): Promise<Host[]>;
  addHost(name: string, host: string, port: number, user: string): Promise<Host>;
  removeHost(id: string): Promise<void>;
  connect(id: string): Promise<void>;
  pairBegin(id: string): Promise<string>;
  pairFinish(match: boolean): Promise<string>;
  pairCancel(): Promise<void>;
  pairAgain(windowSeconds: number): Promise<void>;
  keyWindow(): Promise<number>;
  keyInvalidated(): Promise<boolean>;
}

export const PORT_FAULT = "SSH port must be a number from 1 to 65535.";
export const CONFIRM_IT_IS_YOU = "Confirm it's you.";
export const KEY_NOT_ACCEPTED = "The host did not accept this phone's key";
export const KEY_INVALIDATED = "The phone's fingerprints or face unlock changed";
export const UNLOCK_CHANGED = "Your fingerprints or face unlock changed, so the old key no longer works.";
export const KEY_HEADING = "Key";
export const PAIR_AGAIN_ASK = "Make a new key for this phone? Each remote needs the new key before this phone can connect again.";
export const UNLOCK_HEADING = "Stay unlocked";
export const KEY_WINDOWS: readonly { seconds: number; label: string }[] = [
  { seconds: 0, label: "Every connect" },
  { seconds: 3600, label: "1 hour" },
  { seconds: 28800, label: "8 hours" },
  { seconds: 86400, label: "24 hours" },
  { seconds: 604800, label: "7 days" },
];
export const DEFAULT_KEY_WINDOW = 28800;
export const windowAsk = (seconds: number): string => {
  const label = KEY_WINDOWS.find((choice) => choice.seconds === seconds)?.label ?? "";
  const stays = seconds === 0 ? "that asks for your fingerprint on every connect" : `that stays unlocked for ${label}`;
  return `Make a new key ${stays}? Each remote needs the new key before this phone can connect again.`;
};
export const NO_REMOTES = "No remotes yet.";

export const PAIR_HEADING = "Does the remote show the same number?";
export const PAIR_WAITING = "Waiting for the remote. Choose It matches there, then allow the card.";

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

export const removeAsk = (host: Host): string => `Remove ${host.name}?`;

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

type Tone = "hint" | "error";

function setNote(note: HTMLElement, text: string, tone: Tone = "hint") {
  note.textContent = text;
  note.className = tone === "error" ? "field-error" : "hint";
  note.hidden = text === "";
}

function setBanner(banner: HTMLElement, text: string) {
  banner.textContent = text;
  banner.hidden = text === "";
}

export type Deps = {
  root: HTMLElement;
  region: HTMLElement;
  api: Api;
  fragment: string;
};

export type Connections = { ready: Promise<void>; dropped: (fragment: string) => void };

type RemoteRow = { node: HTMLElement; connect: HTMLButtonElement; pairAgain: HTMLButtonElement; pair: () => Promise<void>; remove: () => void };

export function mountConnections({ root, region, api, fragment }: Deps): Connections {
  const known = new Map<string, Host>();
  const remotes = new Map<string, RemoteRow>();
  let pairingActive = false;

  const announce = (text: string) => {
    region.textContent = "";
    region.textContent = text;
  };

  const title = h("h1", { tabindex: "-1" }, "Silly-Cone Valley");
  const banner = h("p", { class: "banner", hidden: true });
  const hostsError = h("p", { class: "field-error", hidden: true });
  const empty = h("p", { class: "hint", hidden: true }, NO_REMOTES);
  const list = h("ul", { class: "rows", "aria-labelledby": "hosts-heading" });

  function lockPairs(active: boolean) {
    pairingActive = active;
    for (const remote of remotes.values()) remote.pairAgain.disabled = active;
    addButton.disabled = active;
  }

  function remoteRow(host: Host): RemoteRow {
    const note = h("p", { hidden: true });
    const connect = iconButton("play", `Connect to ${host.name}`, "primary");
    const edit = iconButton("pencil", `Edit ${host.name}`);
    edit.setAttribute("aria-expanded", "false");
    const pairAgain = h("button", { type: "button", class: "has-icon" }, pixelIcon("key"), "Pair again");
    const trash = iconButton("trash", `Remove ${host.name}`, "quiet-danger");
    const editActions = h("div", { class: "actions" }, pairAgain, trash);
    const confirmRemove = h("button", { type: "button", class: "danger" }, "Remove");
    const keep = h("button", { type: "button" }, "Keep");
    const confirm = h("div", { class: "confirm", hidden: true }, h("p", {}, removeAsk(host)), h("div", { class: "actions" }, confirmRemove, keep));
    const panelId = `edit-${host.id}`;
    const panel = h("div", { id: panelId, hidden: true }, editActions, confirm);
    edit.setAttribute("aria-controls", panelId);
    const status = h("p", { class: "pair-status", tabindex: "-1" }, PAIR_HEADING);
    const codeLine = h("p", { class: "pair-code" });
    const same = h("button", { type: "button", class: "primary" }, "Same number");
    const different = h("button", { type: "button" }, "Different number");
    const pairing = h("div", { class: "pairing", hidden: true }, status, codeLine, h("div", { class: "actions" }, same, different));
    const node = h(
      "li",
      { class: "row row-end", "data-host-id": host.id },
      h("div", { class: "row-name" }, h("span", { class: "row-title" }, host.name), h("span", { class: "row-meta mono" }, addressLine(host))),
      h("div", { class: "row-buttons" }, connect, edit),
      panel,
      pairing,
      note,
    );

    const say = (text: string, tone: Tone = "hint") => setNote(note, text, tone);

    const setBusy = (busy: boolean) => {
      connect.disabled = busy;
      trash.disabled = busy;
    };

    const openEdit = () => {
      panel.hidden = false;
      edit.setAttribute("aria-expanded", "true");
    };
    const closeEdit = () => {
      panel.hidden = true;
      edit.setAttribute("aria-expanded", "false");
    };
    const closeConfirm = () => {
      confirm.hidden = true;
      editActions.hidden = false;
    };
    const emphasizePair = (on: boolean) => {
      pairAgain.className = on ? "has-icon primary" : "has-icon";
    };

    const endPairing = (sentence: string, tone: Tone, matched: boolean) => {
      pairing.hidden = true;
      same.disabled = false;
      different.disabled = false;
      say(sentence, tone);
      announce(sentence);
      setBusy(false);
      lockPairs(false);
      if (matched) {
        connect.focus();
        return;
      }
      openEdit();
      pairAgain.focus();
    };

    const showCode = (code: string) => {
      codeLine.replaceChildren(
        ...groupCode(code).map((group) => h("span", { "aria-hidden": "true" }, group)),
        h("span", { class: "visually-hidden" }, [...code].join(" ")),
      );
      pairing.hidden = false;
      say("");
      announce(numberAnnouncement(code));
      status.focus();
    };

    const pair = async () => {
      setBusy(true);
      lockPairs(true);
      emphasizePair(false);
      closeEdit();
      say(pairingText(host.name));
      announce(pairingText(host.name));
      let code: string;
      try {
        code = await api.pairBegin(host.id);
      } catch (error) {
        endPairing(sentenceOf(error), "error", false);
        return;
      }
      showCode(code);
    };
    pairAgain.addEventListener("click", () => void pair());

    const answer = async (match: boolean) => {
      same.disabled = true;
      different.disabled = true;
      if (match) {
        say(PAIR_WAITING);
        announce(PAIR_WAITING);
      }
      let sentence: string;
      try {
        sentence = await api.pairFinish(match);
      } catch (error) {
        endPairing(sentenceOf(error), "error", false);
        return;
      }
      endPairing(sentence, match ? "hint" : "error", match);
    };
    same.addEventListener("click", () => void answer(true));
    different.addEventListener("click", () => void answer(false));

    connect.addEventListener("click", async () => {
      setBusy(true);
      emphasizePair(false);
      say(CONFIRM_IT_IS_YOU);
      announce(CONFIRM_IT_IS_YOU);
      try {
        await api.connect(host.id);
      } catch (error) {
        const sentence = sentenceOf(error);
        say(sentence, "error");
        announce(sentence);
        setBusy(false);
        connect.focus();
        const repair = repairFor(sentence);
        if (repair === "add-key") {
          openEdit();
          emphasizePair(true);
          pairAgain.focus();
        }
        if (repair === "new-key") {
          showNewKeyRepair();
          keySection.scrollIntoView({ block: "nearest", behavior: "auto" });
        }
      }
    });

    edit.addEventListener("click", () => {
      if (panel.hidden) {
        openEdit();
        return;
      }
      closeConfirm();
      closeEdit();
    });
    trash.addEventListener("click", () => {
      say("");
      editActions.hidden = true;
      confirm.hidden = false;
      confirmRemove.focus();
    });
    keep.addEventListener("click", () => {
      closeConfirm();
      trash.focus();
    });
    confirmRemove.addEventListener("click", async () => {
      confirmRemove.disabled = true;
      try {
        await api.removeHost(host.id);
      } catch (error) {
        const sentence = sentenceOf(error);
        confirmRemove.disabled = false;
        closeConfirm();
        say(sentence, "error");
        announce(sentence);
        trash.focus();
        return;
      }
      known.delete(host.id);
      remotes.delete(host.id);
      node.remove();
      refreshList();
      announce(`Removed ${host.name}.`);
      title.focus();
    });

    return { node, connect, pairAgain, pair, remove: () => node.remove() };
  }

  function addRemote(host: Host): RemoteRow {
    known.set(host.id, host);
    const remote = remoteRow(host);
    remotes.set(host.id, remote);
    list.append(remote.node);
    refreshList();
    return remote;
  }

  const nameField = h("input", { id: "add-name", name: "name", type: "text", autocomplete: "off", autocapitalize: "none", spellcheck: "false", maxlength: "40" });
  const addressField = h("input", { id: "add-address", name: "address", type: "text", autocomplete: "off", autocapitalize: "none", spellcheck: "false", inputmode: "url" });
  const portField = h("input", { id: "add-port", name: "port", type: "text", autocomplete: "off", inputmode: "numeric" });
  const userField = h("input", { id: "add-user", name: "user", type: "text", autocomplete: "off", autocapitalize: "none", spellcheck: "false" });
  portField.value = "22";
  const portError = h("p", { class: "field-error", id: "add-port-error", hidden: true });
  const formError = h("p", { class: "field-error", hidden: true });
  const addButton = h("button", { type: "submit", class: "primary" }, "Add and pair");
  const cancelAdd = h("button", { type: "button", class: "quiet" }, "Cancel");
  const field = (label: string, id: string, input: HTMLElement, extra?: HTMLElement) => h("div", { class: "field" }, h("label", { for: id }, label), input, extra);
  const form = h(
    "form",
    { class: "task-form", novalidate: true },
    field("Name", "add-name", nameField),
    field("Address (host name or IP)", "add-address", addressField),
    h("div", { class: "field-grid" }, field("SSH port", "add-port", portField, portError), field("User", "add-user", userField)),
    h("div", { class: "actions" }, addButton, cancelAdd),
    formError,
  );
  const formPanel = h("section", { class: "panel", "aria-labelledby": "add-heading", hidden: true }, h("h2", { id: "add-heading" }, "Add a Remote"), form);
  const openAdd = h("button", { type: "button", class: "has-icon" }, pixelIcon("plus"), "Add a Remote");

  function showForm(open: boolean) {
    formPanel.hidden = !open;
    openAdd.hidden = open;
    cancelAdd.hidden = known.size === 0;
  }

  function refreshList() {
    empty.hidden = known.size > 0;
    if (known.size === 0) showForm(true);
  }

  openAdd.addEventListener("click", () => {
    showForm(true);
    nameField.focus();
  });
  cancelAdd.addEventListener("click", () => {
    showForm(false);
    openAdd.focus();
  });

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
    let remote: RemoteRow;
    try {
      const added = await api.addHost(nameField.value.trim(), addressField.value.trim(), port, userField.value.trim());
      remote = addRemote(added);
      nameField.value = "";
      addressField.value = "";
      portField.value = "22";
      userField.value = "";
      showForm(false);
      announce(`Added ${added.name}.`);
    } catch (error) {
      const sentence = sentenceOf(error);
      setNote(formError, sentence, "error");
      announce(sentence);
      addButton.disabled = pairingActive;
      addButton.focus();
      return;
    }
    await remote.pair();
    addButton.disabled = pairingActive;
  });

  const attention = h("p", { class: "banner", hidden: true });
  const keyNote = h("p", { class: "hint", hidden: true });
  const keyButton = iconButton("key", "Make a new key");
  const makeKey = h("button", { type: "button", class: "danger" }, "Make new key");
  const keepKey = h("button", { type: "button" }, "Keep");
  const keyActions = h("div", { class: "row-buttons" }, keyButton);
  const keyAsk = h("p", {}, PAIR_AGAIN_ASK);
  const keyConfirm = h("div", { class: "confirm", hidden: true }, keyAsk, h("div", { class: "actions" }, makeKey, keepKey));
  const windowSelect = h("select", { id: "key-window", name: "key window", "aria-labelledby": "key-window-title" }, ...KEY_WINDOWS.map((choice) => h("option", { value: String(choice.seconds) }, choice.label)));
  let currentWindow = DEFAULT_KEY_WINDOW;
  let chosenWindow = DEFAULT_KEY_WINDOW;
  windowSelect.value = String(currentWindow);
  const keySection = h(
    "ul",
    { class: "rows", id: "pair", "aria-labelledby": "phone-heading" },
    h("li", { class: "row row-end" }, h("div", { class: "row-name" }, h("span", { class: "row-title" }, KEY_HEADING)), keyActions, keyConfirm, keyNote),
    h("li", { class: "row row-end" }, h("div", { class: "row-name" }, h("span", { class: "row-title", id: "key-window-title" }, UNLOCK_HEADING)), windowSelect),
  );

  function showNewKeyRepair() {
    setBanner(attention, UNLOCK_CHANGED);
    keyButton.className = "icon primary";
  }

  function askForKey(seconds: number, text: string) {
    chosenWindow = seconds;
    keyAsk.textContent = text;
    setNote(keyNote, "");
    keyActions.hidden = true;
    keyConfirm.hidden = false;
    windowSelect.disabled = true;
    makeKey.focus();
  }

  function closeKeyAsk() {
    keyConfirm.hidden = true;
    keyActions.hidden = false;
    windowSelect.disabled = false;
    windowSelect.value = String(currentWindow);
  }

  keyButton.addEventListener("click", () => askForKey(currentWindow, PAIR_AGAIN_ASK));
  windowSelect.addEventListener("change", () => {
    const seconds = Number(windowSelect.value);
    if (seconds === currentWindow) return;
    askForKey(seconds, windowAsk(seconds));
  });
  keepKey.addEventListener("click", () => {
    closeKeyAsk();
    keyButton.focus();
  });
  makeKey.addEventListener("click", async () => {
    makeKey.disabled = true;
    try {
      await api.pairAgain(chosenWindow);
      currentWindow = chosenWindow;
      setBanner(attention, "");
      keyButton.className = "icon";
      closeKeyAsk();
      announce("Made a new key. Pair it with each remote.");
      keyButton.focus();
    } catch (error) {
      const sentence = sentenceOf(error);
      closeKeyAsk();
      setNote(keyNote, sentence, "error");
      announce(sentence);
      keyButton.focus();
    }
    makeKey.disabled = false;
  });

  function dropped(next: string) {
    const id = droppedId(next);
    if (id === null) return;
    const host = known.get(id);
    const text = droppedText(host?.name ?? "the remote");
    setBanner(banner, text);
    announce(text);
    remotes.get(id)?.connect.focus();
  }

  root.append(
    h(
      "section",
      {},
      banner,
      title,
      h("h2", { id: "hosts-heading", class: "section-title" }, "Remotes"),
      empty,
      hostsError,
      list,
      h("div", { class: "actions" }, openAdd),
      formPanel,
      h("h2", { id: "phone-heading", class: "section-title" }, "This phone"),
      attention,
      keySection,
    ),
  );

  async function load() {
    await api.pairCancel().catch(() => undefined);
    try {
      for (const host of await api.hosts()) addRemote(host);
      refreshList();
    } catch (error) {
      const sentence = sentenceOf(error);
      setNote(hostsError, sentence, "error");
      announce(sentence);
    }
    dropped(fragment);
    if (await api.keyInvalidated().catch(() => false)) showNewKeyRepair();
    currentWindow = await api.keyWindow().catch(() => DEFAULT_KEY_WINDOW);
    windowSelect.value = String(currentWindow);
  }

  return { ready: load(), dropped };
}

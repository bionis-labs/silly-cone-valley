import type { Store } from "../store.ts";
import { createPairedPhones } from "./pairedphones.ts";
import { createPairingBlock } from "./pairingsection.ts";
import { settingsSection } from "./ui.ts";

export function createPhoneSection(store: Store): { node: HTMLElement; load: () => Promise<void>; stop: () => void } {
  const paired = createPairedPhones(store);
  const pairing = createPairingBlock(store, () => void paired.load());
  return { node: settingsSection("settings-phone", "Phone", pairing.node, paired.node), load: () => Promise.all([pairing.load(), paired.load()]).then(() => undefined), stop: pairing.stop };
}

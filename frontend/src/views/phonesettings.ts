import type { Store } from "../store.ts";
import { createPairingBlock } from "./pairingsection.ts";
import { settingsSection } from "./ui.ts";

export function createPhoneSection(store: Store): { node: HTMLElement; load: () => Promise<void>; stop: () => void } {
  const pairing = createPairingBlock(store);
  return { node: settingsSection("settings-phone", "Phone", pairing.node), load: pairing.load, stop: pairing.stop };
}

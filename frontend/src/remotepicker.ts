declare global {
  interface Window {
    scvRemotes?: { pick: () => void };
  }
}

export function openRemotes(target: Pick<Window, "scvRemotes"> = window): boolean {
  const picker = target.scvRemotes;
  if (picker === undefined) return false;
  picker.pick();
  return true;
}

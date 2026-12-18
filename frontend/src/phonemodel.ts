export const alreadyThereText = "Already there. If the phone still cannot connect, remove it under Paired phones and pair it again.";

export const addedText = (added: boolean): string => (added ? "Phone added." : alreadyThereText);

const SHOWN_FINGERPRINT = 18;

export const NO_PAIRED_PHONES = "No phones paired.";

export const phoneName = (comment: string): string => (comment === "" ? "Phone" : comment);

export const shortFingerprint = (fingerprint: string): string => (fingerprint.length > SHOWN_FINGERPRINT ? `${fingerprint.slice(0, SHOWN_FINGERPRINT)}…` : fingerprint);

export const removedText = (name: string, removed: number): string => (removed > 0 ? `Removed ${name}.` : `${name} was already gone.`);

export const alreadyThereText = "Already there. If the phone still cannot connect, the line written earlier may point to a different app location or port; remove it from ~/.ssh/authorized_keys and add the phone again.";

export const addedText = (added: boolean): string => (added ? "Phone added." : alreadyThereText);

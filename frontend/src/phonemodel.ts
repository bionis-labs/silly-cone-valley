export const phoneKeyType = "ecdsa-sha2-nistp256";
export const maxPhoneComment = 80;

export const alreadyThereText = "Already there. If the phone still cannot connect, the line written earlier may point to a different app location or port; remove it from ~/.ssh/authorized_keys and add the phone again.";

export const addedText = (added: boolean): string => (added ? "Phone added." : alreadyThereText);

const HIDDEN = /[\p{C}\p{Zl}\p{Zp}\p{Zs}\p{Bidi_Control}\p{Variation_Selector}\p{Default_Ignorable_Code_Point}\u2800\ufffc\u23ce]/u;
const BASE64 = /^[A-Za-z0-9+/]+={0,2}$/;

export const trimmedKey = (text: string): string => text.trim();

function commentFault(comment: string): string | null {
  if (comment === "" || comment.startsWith(" ") || comment.endsWith(" ") || comment.includes("  ")) return "The name after the key cannot start or end with a space, or hold two spaces in a row.";
  if ([...comment].some((char) => char !== " " && HIDDEN.test(char))) return "The name after the key has a hidden character.";
  if (comment.includes('"')) return "The name after the key cannot hold a double quote.";
  if ([...comment].length > maxPhoneComment) return `The name after the key is at most ${maxPhoneComment} characters.`;
  return null;
}

export function phoneKeyFault(text: string): string | null {
  if (text === "") return "Paste the phone's key.";
  if (/\p{Cc}/u.test(text)) return "The key must be one line.";
  const [type, rest = ""] = splitOnce(text);
  if (type !== phoneKeyType) return `The key must start with ${phoneKeyType}.`;
  const [blob, comment] = splitOnce(rest);
  if (!BASE64.test(blob) || blob.length % 4 !== 0) return `The key needs its second part, the base64 text after ${phoneKeyType}.`;
  return comment === undefined ? null : commentFault(comment);
}

function splitOnce(text: string): [string, string | undefined] {
  const at = text.indexOf(" ");
  return at < 0 ? [text, undefined] : [text.slice(0, at), text.slice(at + 1)];
}

export type DiffLine = { kind: "context" | "add" | "del"; text: string; noEol: boolean };
type Hunk = { oldStart: number; newStart: number; lines: DiffLine[] };
export type FileStatus = "changed" | "added" | "deleted";
export type FileDiff = { path: string; oldPath?: string; status: FileStatus; hunks: Hunk[] };

const hunkHeader = /^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@/;
const escapes: Record<string, number> = { t: 9, n: 10, r: 13, "\\": 92, '"': 34 };

function unquote(raw: string): string {
  if (!raw.startsWith('"') || !raw.endsWith('"') || raw.length < 2) return raw;
  const bytes: number[] = [];
  const inner = raw.slice(1, -1);
  for (let at = 0; at < inner.length; at++) {
    const octal = inner.slice(at + 1, at + 4);
    if (inner[at] === "\\" && /^[0-7]{3}$/.test(octal)) {
      bytes.push(parseInt(octal, 8));
      at += 3;
    } else if (inner[at] === "\\" && escapes[inner[at + 1]] !== undefined) {
      bytes.push(escapes[inner[at + 1]]);
      at++;
    } else {
      const char = String.fromCodePoint(inner.codePointAt(at)!);
      for (const byte of new TextEncoder().encode(char)) bytes.push(byte);
      at += char.length - 1;
    }
  }
  return new TextDecoder().decode(Uint8Array.from(bytes));
}

function stripPrefix(path: string): string {
  return /^[ab]\//.test(path) ? path.slice(2) : path;
}

export function pathOf(raw: string): string {
  return stripPrefix(unquote(raw.split("\t")[0].trimEnd()));
}

export function gitHeaderPath(rest: string): string {
  const half = (rest.length - 1) / 2;
  if (Number.isInteger(half) && rest.slice(0, half).startsWith("a/") && rest.slice(half + 1) === `b/${rest.slice(2, half)}`) return rest.slice(half + 3);
  const quoted = rest.match(/^("(?:[^"\\]|\\.)*"|\S+) ("(?:[^"\\]|\\.)*"|.+)$/);
  return quoted ? pathOf(quoted[2]) : rest;
}

export function parseDiff(text: string): FileDiff[] {
  const lines = text.split("\n").map((line) => (line.endsWith("\r") ? line.slice(0, -1) : line));
  if (lines[lines.length - 1] === "") lines.pop();
  const files: FileDiff[] = [];
  let file: FileDiff | null = null;
  const open = (path: string): FileDiff => {
    const fresh: FileDiff = { path, status: "changed", hunks: [] };
    files.push(fresh);
    return fresh;
  };

  let at = 0;
  while (at < lines.length) {
    const line = lines[at];
    if (line.startsWith("diff --git ")) {
      file = open(gitHeaderPath(line.slice("diff --git ".length)));
      at++;
    } else if (file !== null && file.hunks.length === 0 && line.startsWith("new file mode")) {
      file.status = "added";
      at++;
    } else if (file !== null && file.hunks.length === 0 && line.startsWith("deleted file mode")) {
      file.status = "deleted";
      at++;
    } else if (line.startsWith("--- ") && lines[at + 1]?.startsWith("+++ ")) {
      const before = line.slice(4);
      const after = lines[at + 1].slice(4);
      if (file === null || file.hunks.length > 0) file = open("");
      file.path = pathOf(after === "/dev/null" ? before : after);
      if (before !== "/dev/null" && pathOf(before) !== file.path) file.oldPath = pathOf(before);
      if (before === "/dev/null") file.status = "added";
      else if (after === "/dev/null") file.status = "deleted";
      at += 2;
    } else if (hunkHeader.test(line)) {
      const found = line.match(hunkHeader)!;
      file ??= open("");
      const hunk: Hunk = { oldStart: Number(found[1]), newStart: Number(found[3]), lines: [] };
      file.hunks.push(hunk);
      let oldLeft = found[2] === undefined ? 1 : Number(found[2]);
      let newLeft = found[4] === undefined ? 1 : Number(found[4]);
      at++;
      while (at < lines.length && (oldLeft > 0 || newLeft > 0 || lines[at].startsWith("\\"))) {
        const body = lines[at];
        const sign = body[0] ?? " ";
        if (sign === "\\") {
          const last = hunk.lines[hunk.lines.length - 1];
          if (last !== undefined) last.noEol = true;
        } else if (sign === " " && oldLeft > 0 && newLeft > 0) {
          hunk.lines.push({ kind: "context", text: body.slice(1), noEol: false });
          oldLeft--;
          newLeft--;
        } else if (sign === "-" && oldLeft > 0) {
          hunk.lines.push({ kind: "del", text: body.slice(1), noEol: false });
          oldLeft--;
        } else if (sign === "+" && newLeft > 0) {
          hunk.lines.push({ kind: "add", text: body.slice(1), noEol: false });
          newLeft--;
        } else break;
        at++;
      }
    } else at++;
  }
  return files;
}

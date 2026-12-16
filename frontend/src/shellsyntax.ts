export type ShellKind = "text" | "cmd" | "flag" | "str" | "op" | "var";
export type ShellToken = { kind: ShellKind; text: string };

const separators = new Set(["|", "||", "&&", ";", "&", "(", "{"]);
const keywords = new Set(["if", "then", "else", "elif", "do", "while", "until", "time", "!"]);
const operator = /^(?:\d*>>?&?\d*|\d*<|&&|\|\||[|;&(){}])/;
const assignment = /^[A-Za-z_][A-Za-z0-9_]*=/;
const quoted = /^(?:'[^']*'?|"(?:\\.|[^"\\])*"?)/;
const word = /^(?:\\.|[^\s'"|&;(){}<>\\])+/;
const space = /^\s+/;

export function shellTokens(command: string): ShellToken[] {
  const tokens: ShellToken[] = [];
  let rest = command;
  let atCommand = true;
  const take = (kind: ShellKind, text: string) => {
    tokens.push({ kind, text });
    rest = rest.slice(text.length);
  };
  while (rest !== "") {
    const blank = rest.match(space)?.[0];
    if (blank !== undefined) {
      if (blank.includes("\n")) atCommand = true;
      take("text", blank);
      continue;
    }
    const text = rest.match(quoted)?.[0];
    if (text !== undefined) {
      take("str", text);
      atCommand = false;
      continue;
    }
    const glue = rest.match(operator)?.[0];
    if (glue !== undefined) {
      take("op", glue);
      if (separators.has(glue)) atCommand = true;
      continue;
    }
    const piece = rest.match(word)?.[0] ?? rest[0];
    if (piece.startsWith("$")) take("var", piece);
    else if (atCommand && assignment.test(piece)) take("var", piece);
    else if (atCommand && keywords.has(piece)) take("op", piece);
    else if (atCommand) {
      take("cmd", piece);
      atCommand = false;
    } else take(piece.startsWith("-") && piece.length > 1 ? "flag" : "text", piece);
  }
  return tokens;
}

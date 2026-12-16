const startOf = /^(?:const|function) ([A-Za-z_$][\w$]*)\b/;
const continues = (line) => line === "" || /^\s|^[}\])]/.test(line);
const everywhere = ["LOOK", "outfitOf", "charVox"];

export function declarationsOf(source) {
  const lines = source.replace(/\n$/, "").split("\n");
  const declarations = [];
  const strays = [];
  let exported = [];
  let current = null;
  const close = () => {
    if (current) declarations.push({ name: current.name, text: current.lines.join("\n") });
    current = null;
  };
  for (const line of lines) {
    const start = startOf.exec(line);
    const exportLine = /^export \{ ([^}]*) \};?$/.exec(line);
    if (start) {
      close();
      current = { name: start[1], lines: [line] };
    } else if (exportLine) {
      close();
      exported = exportLine[1].split(",").map((name) => name.trim());
    } else if (current && continues(line)) {
      current.lines.push(line);
    } else if (line !== "") {
      strays.push(line);
    }
  }
  close();
  return { declarations, exported, strays };
}

const extent = (lines, from) => {
  let to = from + 1;
  while (to < lines.length && continues(lines[to])) to++;
  while (lines[to - 1] === "") to--;
  return to;
};

const startsOf = (lines, name) => lines.flatMap((line, at) => (startOf.exec(line)?.[1] === name ? [at] : []));

export function sync(page, declarations) {
  const lines = page.split("\n");
  const changed = [];
  const problems = [];
  const holdsAny = declarations.some(({ name }) => startsOf(lines, name).length > 0);
  if (!holdsAny) return { page, changed, problems };
  const carriesModel = startsOf(lines, "charVox").length > 0;
  for (const { name, text } of declarations) {
    const starts = startsOf(lines, name);
    if (starts.length > 1) problems.push(`${name} is declared ${starts.length} times`);
    else if (starts.length === 0 && carriesModel && everywhere.includes(name)) problems.push(`${name} is missing`);
    if (starts.length !== 1) continue;
    const to = extent(lines, starts[0]);
    const wanted = text.replace(/\n+$/, "");
    if (lines.slice(starts[0], to).join("\n") === wanted) continue;
    lines.splice(starts[0], to - starts[0], ...wanted.split("\n"));
    changed.push(name);
  }
  return { page: lines.join("\n"), changed, problems };
}

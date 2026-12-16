import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const repo = new URL("../", import.meta.url);
const read = (path) => readFileSync(new URL(path, repo), "utf8").replaceAll("\r\n", "\n");
const inputPath = "scripts/skills-catalogue-input.json";
const tablePath = "domain/testdata/skill_roles.txt";
const target = "drivers/skillfs/catalogue.json";
const mode = process.argv[2] ?? "--write";
if (!["--write", "--check", "--resolve"].includes(mode)) {
  console.error("usage: node scripts/skills-catalogue.mjs [--write | --check | --resolve]");
  process.exit(2);
}

const git = (args, cwd) => execFileSync("git", args, { cwd, encoding: "utf8", stdio: ["ignore", "pipe", "pipe"], env: { ...process.env, GIT_TERMINAL_PROMPT: "0" } });
const input = JSON.parse(read(inputPath));

if (mode === "--resolve") {
  const heads = new Map();
  const dropped = [];
  const kept = [];
  for (const skill of input.skills) {
    if (skill.commit) {
      kept.push(skill);
      continue;
    }
    try {
      if (!heads.has(skill.source)) heads.set(skill.source, git(["ls-remote", `https://github.com/${skill.source}.git`, "HEAD"]).split("\t")[0]);
      const commit = heads.get(skill.source);
      if (!/^[0-9a-f]{40}$/.test(commit)) throw new Error("no HEAD");
      const dir = mkdtempSync(join(tmpdir(), "skills-catalogue-"));
      try {
        git(["init", "-q"], dir);
        git(["fetch", "-q", "--depth", "1", `https://github.com/${skill.source}.git`, commit], dir);
        git(["cat-file", "-e", `${commit}:${skill.path === "." ? "SKILL.md" : `${skill.path}/SKILL.md`}`], dir);
      } finally {
        rmSync(dir, { recursive: true, force: true });
      }
      kept.push({ ...skill, commit });
    } catch (error) {
      dropped.push(`${skill.name} (${skill.source}): ${String(error.stderr ?? error.message).trim().split("\n")[0]}`);
    }
  }
  writeFileSync(new URL(inputPath, repo), `${JSON.stringify({ skills: kept }, null, 2)}\n`);
  console.log(`${kept.length} skills pinned, ${dropped.length} left out`);
  for (const line of dropped) console.log(`left out: ${line}`);
  process.exit(0);
}

const rows = read(tablePath).trimEnd().split("\n").map((line) => line.split("\t"));
const recommended = new Set(rows.filter(([kind]) => kind === "core" || kind === "also").flatMap(([, , names]) => (names === "-" ? [] : names.split(","))));

const unpinned = input.skills.filter((s) => !s.commit).map((s) => s.name);
if (unpinned.length > 0) {
  console.error(`no commit for ${unpinned.join(", ")}; run: node scripts/skills-catalogue.mjs --resolve`);
  process.exit(1);
}
const names = new Set(input.skills.map((s) => s.name));
const unknown = [...recommended].filter((name) => !names.has(name));
if (unknown.length > 0) {
  console.error(`${tablePath} recommends skills that are not in ${inputPath}: ${unknown.join(", ")}`);
  process.exit(1);
}

const skills = [...input.skills]
  .sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0))
  .map((s) => ({
    name: s.name,
    source: s.source,
    path: s.path,
    commit: s.commit,
    user_run: s.userRun,
    description: s.description,
  }));
const text = `${JSON.stringify({ skills }, null, 2)}\n`;

if (mode === "--check") {
  if (read(target) !== text) {
    console.error(`${target} is out of date: run node scripts/skills-catalogue.mjs --write`);
    process.exit(1);
  }
  console.log(`${target} is current (${skills.length} skills)`);
} else {
  writeFileSync(new URL(target, repo), text);
  console.log(`wrote ${target} (${skills.length} skills)`);
}

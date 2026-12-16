import { spawn, spawnSync } from "node:child_process";

const HEAP_MB = Number(process.env.SCV_TEST_HEAP_MB ?? 1536);
const CHILD_RSS_MB = Number(process.env.SCV_TEST_RSS_MB ?? 3072);
const CHILD_SECONDS = Number(process.env.SCV_TEST_CHILD_SECONDS ?? 180);
const RUN_SECONDS = Number(process.env.SCV_TEST_RUN_SECONDS ?? 1500);
const patterns = process.argv.slice(2);

const elapsedSeconds = (etime) => {
  const [days, clock] = etime.includes("-") ? etime.split("-") : ["0", etime];
  const parts = clock.split(":").map(Number);
  while (parts.length < 3) parts.unshift(0);
  return Number(days) * 86400 + parts[0] * 3600 + parts[1] * 60 + parts[2];
};

const members = (group) => {
  const listed = spawnSync("ps", ["-axo", "pid=,pgid=,rss=,etime="], { encoding: "utf8" });
  return listed.stdout
    .split("\n")
    .map((line) => line.trim().split(/\s+/))
    .filter((cols) => cols.length === 4 && Number(cols[1]) === group)
    .map(([pid, , rss, etime]) => ({ pid: Number(pid), rssMb: Number(rss) / 1024, seconds: elapsedSeconds(etime) }));
};

const UNITS = { B: 1 / 1048576, K: 1 / 1024, M: 1, G: 1024, T: 1048576 };

const footprints = () => {
  if (process.platform !== "darwin") return new Map();
  const listed = spawnSync("top", ["-l", "1", "-o", "mem", "-n", "40", "-stats", "pid,mem"], { encoding: "utf8" });
  const sizes = new Map();
  for (const line of listed.stdout.split("\n")) {
    const match = /^\s*(\d+)\s+([\d.]+)([BKMGT])[+-]?\s*$/.exec(line);
    if (match !== null) sizes.set(Number(match[1]), Number(match[2]) * UNITS[match[3]]);
  }
  return sizes;
};

const runner = spawn(process.execPath, [`--max-old-space-size=${HEAP_MB}`, "--test", "--test-timeout=120000", ...(patterns.length > 0 ? patterns : ["src/**/*.test.ts", "../cmd/scv-mobile/frontend/src/**/*.test.ts"])], { stdio: "inherit", detached: true });
const group = runner.pid;
const started = Date.now();
let verdict = null;

const killGroup = () => {
  try {
    process.kill(-group, "SIGKILL");
  } catch {}
};

const watch = setInterval(() => {
  if ((Date.now() - started) / 1000 > RUN_SECONDS) {
    verdict = `the test run passed ${RUN_SECONDS} seconds`;
    return killGroup();
  }
  const sizes = footprints();
  for (const member of members(group)) {
    if (member.pid === group) continue;
    const used = Math.max(member.rssMb, sizes.get(member.pid) ?? 0);
    const reason = used > CHILD_RSS_MB ? `${Math.round(used)} MB of memory` : member.seconds > CHILD_SECONDS ? `${member.seconds} seconds running` : null;
    if (reason === null) continue;
    verdict = `a test process (pid ${member.pid}) was killed: ${reason}`;
    console.error(verdict);
    try {
      process.kill(member.pid, "SIGKILL");
    } catch {}
  }
}, 2000);

for (const signal of ["SIGINT", "SIGTERM", "SIGHUP"]) {
  process.on(signal, () => {
    killGroup();
    process.exit(130);
  });
}

runner.on("exit", (code, signal) => {
  clearInterval(watch);
  killGroup();
  if (verdict !== null) console.error(verdict);
  process.exit(verdict !== null ? 1 : (code ?? (signal === null ? 1 : 1)));
});

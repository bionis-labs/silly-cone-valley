const minute = 60_000;
const hour = 60 * minute;
const day = 24 * hour;

export const ageTick = 30_000;

export function ageWords(since: string, now: number): string | null {
  const start = Date.parse(since);
  if (Number.isNaN(start)) return null;
  const elapsed = Math.max(0, now - start);
  if (elapsed < minute) return "In this state for under a minute";
  if (elapsed < hour) return `In this state for ${Math.floor(elapsed / minute)} min`;
  if (elapsed < day) {
    const hours = Math.floor(elapsed / hour);
    return `In this state for ${hours} ${hours === 1 ? "hour" : "hours"}`;
  }
  const days = Math.floor(elapsed / day);
  return `In this state for ${days} ${days === 1 ? "day" : "days"}`;
}

export type AgeClock = { now: () => number; every: (run: () => void, ms: number) => () => void };

export function pageClock(): AgeClock {
  return {
    now: () => Date.now(),
    every: (run, ms) => {
      const handle = window.setInterval(run, ms);
      return () => window.clearInterval(handle);
    },
  };
}

type CpuUsage = { user: number; system: number };

declare const process: { cpuUsage(since?: CpuUsage): CpuUsage };

export function cpuMillis<T>(work: () => T): { value: T; ms: number } {
  const started = process.cpuUsage();
  const value = work();
  const spent = process.cpuUsage(started);
  return { value, ms: (spent.user + spent.system) / 1000 };
}

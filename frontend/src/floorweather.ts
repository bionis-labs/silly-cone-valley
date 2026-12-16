export type WeatherKind = "clear" | "partly_cloudy" | "cloudy" | "rain" | "storm" | "snow" | "fog";

export type Outside = { kind: WeatherKind; tempC: number; place: string };

export type WeatherWire = { set: boolean; place: string; outside: { kind: string; temp_c: number; place: string } | null };

export const WEATHER_KINDS: readonly WeatherKind[] = ["clear", "partly_cloudy", "cloudy", "rain", "storm", "snow", "fog"];

const WORDS: Record<WeatherKind, string> = { clear: "clear", partly_cloudy: "partly cloudy", cloudy: "cloudy", rain: "rain", storm: "a storm", snow: "snow", fog: "fog" };

export function outsideOf(wire: WeatherWire | null): Outside | null {
  const outside = wire?.outside;
  if (!outside) return null;
  const kind = WEATHER_KINDS.find((candidate) => candidate === outside.kind);
  if (kind === undefined || !Number.isFinite(outside.temp_c)) return null;
  return { kind, tempC: Math.round(outside.temp_c), place: outside.place };
}

export const outsideText = (outside: Outside): string => `Outside: ${WORDS[outside.kind]}, ${outside.tempC} degrees`;

export const DRIFT_MS = 6000;
export const FLASH_MS = 350;
const FLASH_EVERY = 7;

export const CLOUDY: ReadonlySet<WeatherKind> = new Set(["partly_cloudy", "cloudy", "rain", "storm", "snow"]);

export const cloudCount = (kind: WeatherKind): number => (kind === "partly_cloudy" ? 2 : kind === "cloudy" ? 6 : kind === "clear" || kind === "fog" ? 0 : 5);

export type Conditions = { kind: WeatherKind; drift: number; flash: boolean };

export function conditionsOf(outside: Outside | null, ms: number, motion: boolean): Conditions | null {
  if (outside === null) return null;
  const beat = Math.floor(ms / DRIFT_MS);
  const drifting = motion && CLOUDY.has(outside.kind);
  const flash = motion && outside.kind === "storm" && beat % FLASH_EVERY === 0 && ms % DRIFT_MS < FLASH_MS;
  return { kind: outside.kind, drift: drifting ? beat : 0, flash };
}

export const conditionsKey = (conditions: Conditions | null): string => (conditions === null ? "" : `${conditions.kind}:${conditions.drift}:${conditions.flash ? 1 : 0}`);

export function conditionsDueIn(outside: Outside | null, ms: number, motion: boolean): number | null {
  if (outside === null || !motion) return null;
  const into = ms % DRIFT_MS;
  if (outside.kind === "storm" && Math.floor(ms / DRIFT_MS) % FLASH_EVERY === 0 && into < FLASH_MS) return FLASH_MS - into;
  return CLOUDY.has(outside.kind) ? DRIFT_MS - into : null;
}

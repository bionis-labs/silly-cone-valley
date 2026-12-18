export type PairingState = "off" | "listening" | "offered" | "codeReady" | "phoneConfirmed" | "writing" | "done" | "closed";

export type PairingWire = { state: PairingState; session: string; code: string; port: number; deadline: string; reason: string; peer: string };

export type Phase = "off" | "waiting" | "connected" | "number" | "confirmed" | "writing" | "done" | "closed";

export type PairingView = { phase: Phase; code: string; sentence: string; secondsLeft: number; open: boolean };

const SHOWS_NUMBER: readonly Phase[] = ["number", "confirmed", "writing"];
const OPEN: readonly Phase[] = ["waiting", "connected", "number", "confirmed", "writing"];

const PHASE_OF: Record<PairingState, Phase> = {
  off: "off",
  listening: "waiting",
  offered: "connected",
  codeReady: "number",
  phoneConfirmed: "confirmed",
  writing: "writing",
  done: "done",
  closed: "closed",
};

const CHECK = "Check that your phone shows the same number.";
const FINISHED = "Pairing finished. The phone can connect.";

export const spacedCode = (code: string): string => (code.length === 6 ? `${code.slice(0, 3)} ${code.slice(3)}` : code);

export const spokenCode = (code: string): string => [...code].join(" ");

export function countdown(seconds: number): string {
  const whole = Math.max(0, Math.floor(seconds));
  return `${Math.floor(whole / 60)}:${String(whole % 60).padStart(2, "0")}`;
}

function sentenceOf(snapshot: PairingWire, phase: Phase): string {
  switch (phase) {
    case "waiting":
      return `Waiting for your phone on port ${snapshot.port}.`;
    case "connected":
      return `A phone at ${snapshot.peer} connected. Waiting for its number.`;
    case "number":
    case "confirmed":
      return CHECK;
    case "writing":
      return "Adding the phone.";
    case "done":
      return FINISHED;
    case "closed":
      return snapshot.reason === "" ? "Pairing closed." : snapshot.reason;
    case "off":
      return "";
  }
}

function secondsLeft(deadline: string, now: number): number {
  const at = Date.parse(deadline);
  return Number.isNaN(at) ? 0 : Math.max(0, Math.ceil((at - now) / 1000));
}

export function pairingState(snapshot: PairingWire | null, now: number): PairingView {
  const phase = snapshot === null ? "off" : (PHASE_OF[snapshot.state] ?? "off");
  if (snapshot === null || phase === "off") return { phase: "off", code: "", sentence: "", secondsLeft: 0, open: false };
  const open = OPEN.includes(phase);
  return {
    phase,
    code: SHOWS_NUMBER.includes(phase) ? spacedCode(snapshot.code) : "",
    sentence: sentenceOf(snapshot, phase),
    secondsLeft: open ? secondsLeft(snapshot.deadline, now) : 0,
    open,
  };
}

export const canAllow = (view: PairingView): boolean => view.phase === "confirmed";

export function announcementOf(view: PairingView): string {
  switch (view.phase) {
    case "number":
      return `The number is ${spokenCode(view.code.replace(" ", ""))}. ${view.sentence}`;
    case "confirmed":
      return "Your phone says the numbers match.";
    case "writing":
    case "off":
      return "";
    default:
      return view.sentence;
  }
}

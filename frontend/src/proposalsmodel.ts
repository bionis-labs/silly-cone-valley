import type { NoteProposal } from "./api.ts";
import { visible } from "./format.ts";

export const maxReasonCharacters = 2000;

export const pendingOf = (proposals: readonly NoteProposal[], personaId?: string): NoteProposal[] =>
  proposals.filter((proposal) => proposal.state === "pending" && (personaId === undefined || proposal.persona_id === personaId)).sort((a, b) => Date.parse(a.proposed_at) - Date.parse(b.proposed_at));

export const decidedOf = (proposals: readonly NoteProposal[]): NoteProposal[] =>
  proposals.filter((proposal) => proposal.state !== "pending").sort((a, b) => Date.parse(b.decided_at ?? b.proposed_at) - Date.parse(a.decided_at ?? a.proposed_at));

export const toAcceptText = (count: number): string => `${count} ${count === 1 ? "note" : "notes"} to accept`;

export const sectionTitle = "Notes to accept";


export const titleOf = (proposal: Pick<NoteProposal, "title">): string => visible(proposal.title);

export const acceptedText = (title: string): string => `Accepted “${visible(title)}”. It is now a note in Records.`;

export const rejectedText = (title: string): string => `Rejected “${visible(title)}”. Nothing was written.`;

export const decidedLine = (proposal: NoteProposal): string => {
  if (proposal.state === "accepted") return "Accepted, now a note in Records.";
  return proposal.reason === "" ? "Rejected." : `Rejected: ${visible(proposal.reason)}`;
};

export const reasonCount = (value: string): string => `${[...value].length} of ${maxReasonCharacters} characters`;

export const oneLine = (value: string): string => [...value.replace(/\p{Cc}/gu, " ")].slice(0, maxReasonCharacters).join("");

export function decisionFailure(code: string | undefined, message: string): string {
  if (code === "conflict") return message.replace(/^conflict: /, "");
  if (code === "not_found") return "This note is no longer waiting. It may have been decided in another window.";
  return message;
}

export const proposalsSavedText = (name: string, on: boolean): string => (on ? `${name}'s new notes will wait for you.` : `${name}'s new notes are saved at once.`);

export const noProposalsCapability = "This engine cannot hold notes for approval.";

export const leftWaitingNote = (count: number): string =>
  count === 0 ? "" : `${count} ${count === 1 ? "note is" : "notes are"} still to accept and ${count === 1 ? "stays" : "stay"} there until you decide.`;

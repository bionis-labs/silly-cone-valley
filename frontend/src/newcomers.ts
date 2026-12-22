import { freshOf } from "./fresh.ts";
import { suggestionLabel } from "./needlabel.ts";
import { titleOf } from "./proposalsmodel.ts";
import type { Store } from "./store.ts";

export function newcomerNews(store: Store, say: (text: string) => void): () => void {
  let knownSuggestions: Set<string> | null = null;
  let knownNotes: Set<string> | null = null;
  return () => {
    const suggestions = freshOf(knownSuggestions, store.suggestionsWaiting, ({ suggestion }) => suggestion.id);
    if (suggestions.fresh.length > 0) say(`${store.hostName()} suggests a goal: ${suggestionLabel(suggestions.fresh[0].suggestion).replace(/\.$/, "")}.`);
    knownSuggestions = store.desk !== null ? suggestions.known : null;
    const notes = freshOf(knownNotes, store.notesWaiting, (proposal) => proposal.id);
    if (notes.fresh.length > 0) {
      const [proposal] = notes.fresh;
      const name = store.personaOf(proposal.persona_id)?.name;
      say(`${name === undefined ? "A note waits for you to accept" : `${name} has a note for you to accept`}: ${titleOf(proposal).replace(/\.$/, "")}.`);
    }
    knownNotes = store.proposals !== null ? notes.known : null;
  };
}

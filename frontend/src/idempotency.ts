export type AttemptKey = {
  for(content: string): string;
  done(): void;
};

export function onceKey(newKey: () => string = () => crypto.randomUUID()): AttemptKey {
  let content: string | null = null;
  let key = "";
  return {
    for(next) {
      if (content !== next) {
        content = next;
        key = newKey();
      }
      return key;
    },
    done() {
      content = null;
    },
  };
}

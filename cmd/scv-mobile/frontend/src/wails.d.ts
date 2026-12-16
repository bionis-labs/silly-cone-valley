declare module "@wailsio/runtime/calls.ts" {
  export function ByName(name: string, ...args: unknown[]): Promise<unknown>;
}

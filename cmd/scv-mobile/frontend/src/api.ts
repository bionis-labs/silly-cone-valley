export type Host = { id: string; name: string; address: string; user: string; pinned: boolean };

export interface Api {
  hosts(): Promise<Host[]>;
  addHost(name: string, host: string, port: number, user: string): Promise<Host>;
  removeHost(id: string): Promise<void>;
  connect(id: string): Promise<void>;
  pairBegin(id: string): Promise<string>;
  pairFinish(match: boolean): Promise<string>;
  pairCancel(): Promise<void>;
  pairingKey(): Promise<string>;
  pairAgain(): Promise<void>;
  keyInvalidated(): Promise<boolean>;
}

export const SERVICE = "github.com/bionis-labs/silly-cone-valley/drivers/mobile.Service";

type WireHost = { ID: string; Name: string; Address: string; User: string; Pinned: boolean };

const hostOf = (wire: WireHost): Host => ({ id: wire.ID, name: wire.Name, address: wire.Address, user: wire.User, pinned: wire.Pinned });

async function call<T>(method: string, ...args: unknown[]): Promise<T> {
  const { ByName } = await import("@wailsio/runtime/calls.ts");
  return (await ByName(`${SERVICE}.${method}`, ...args)) as T;
}

export const wailsApi: Api = {
  hosts: async () => (await call<WireHost[]>("Hosts")).map(hostOf),
  addHost: async (name, host, port, user) => hostOf(await call<WireHost>("AddHost", name, host, port, user)),
  removeHost: (id) => call("RemoveHost", id),
  connect: (id) => call("Connect", id),
  pairBegin: (id) => call("PairBegin", id),
  pairFinish: (match) => call("PairFinish", match),
  pairCancel: () => call("PairCancel"),
  pairingKey: () => call("PairingKey"),
  pairAgain: () => call("PairAgain"),
  keyInvalidated: () => call("KeyInvalidated"),
};

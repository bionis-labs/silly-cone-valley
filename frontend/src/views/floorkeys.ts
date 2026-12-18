import type { FakeEvent, TestElement } from "../testing/testdom.ts";

export function keysOn(fake: { activeElement: unknown }) {
  return (host: TestElement, key: string): FakeEvent => {
    const region = host.find("section").find((node) => node.className === "floor-region")!;
    return region.fire("keydown", { key, ctrlKey: false, metaKey: false, altKey: false, target: fake.activeElement });
  };
}

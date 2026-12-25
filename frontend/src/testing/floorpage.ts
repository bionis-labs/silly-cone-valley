import type { Persona, Run, Task } from "../api.ts";
import { Store } from "../store.ts";
import { mountFloor } from "../views/floor.ts";
import { boardOf, deskOf } from "./floorkit.ts";
import { installPage } from "./pageenv.ts";
import { testStage } from "./stageenv.ts";
import { TestElement } from "./testdom.ts";

export function installFloorPage(roster: Persona[]) {
  const page = installPage();

  function open(runs: Run[], tasks: Task[] = []) {
    page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }) });
    page.fake.activeElement = null;
    const stage = testStage(page.fake, { narrow: false, width: 1000, height: 760 });
    const store = new Store();
    store.setPersonas(roster);
    const load = (next: Run[]) => {
      store.load(deskOf(next), null, { board: boardOf(tasks), usage: {} as never, goals: [] });
      stage.flush();
    };
    store.load(deskOf(runs), null, { board: boardOf(tasks), usage: {} as never, goals: [] });
    const host = new TestElement("section", page.fake);
    page.body.append(host);
    const stop = mountFloor(host as unknown as HTMLElement, store, stage.env);
    stage.flush();
    const popup = (kind: string) => host.find("*").find((node) => node.getAttribute("data-popup") === kind)!;
    const tag = (id: string) => host.find("button").find((node) => node.id === `tag-${id}`)!;
    const button = (kind: string, text: string) => popup(kind).find("button").find((node) => node.textContent === text);
    return { store, host, load, popup, tag, button, stop, flush: stage.flush };
  }

  return { page, open };
}

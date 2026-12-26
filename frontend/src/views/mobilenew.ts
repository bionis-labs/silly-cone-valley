import { h } from "../dom.ts";
import { routeHref } from "../mobilemodel.ts";
import type { Store } from "../store.ts";
import { createGoalForm } from "./goalform.ts";
import { createPersonaForm } from "./personaform.ts";
import { createProjectForm } from "./projectform.ts";
import { createRoomForm } from "./roomform.ts";
import { createTaskForm } from "./taskforms.ts";
import { screenHead } from "./pagehead.ts";

export type MobileNew = { node: HTMLElement; render: () => void; stop: () => void };

const screenOf = (title: string, back: { to: string; href: string }, ...body: (HTMLElement | null)[]): { node: HTMLElement } => {
  return { node: h("section", { class: "mobile-screen mobile-goal", "aria-labelledby": "mobile-title" }, screenHead({ title, back }).node, ...body.filter((child): child is HTMLElement => child !== null)) };
};

const needsProject = (): HTMLElement => h("p", { class: "mobile-note", hidden: true }, "Add a project first. ", h("a", { href: routeHref("projects") }, "Open Projects"));

const showNeedsProject = (note: HTMLElement, store: Store) => {
  note.hidden = store.board === null || (store.board.projects ?? []).length > 0;
};

export function createMobileNewGoal(store: Store): MobileNew {
  const back = { to: "Work", href: routeHref("work", "", "goals") };
  const note = needsProject();
  const goalForm = createGoalForm(store, {
    prefix: "mobile-goal",
    phone: true,
    onSubmitted: (goal) => {
      window.location.hash = routeHref("goal", goal.id);
    },
    onCancel: () => {
      window.location.hash = routeHref("work", "", "goals");
    },
  });
  const { node } = screenOf("New goal", back, note, goalForm.form);
  return {
    node,
    render: () => {
      goalForm.refresh();
      showNeedsProject(note, store);
    },
    stop: () => {},
  };
}

export function createMobileNewTask(store: Store): MobileNew {
  const back = { to: "Work", href: routeHref("work", "", "tasks") };
  const note = needsProject();
  const taskForm = createTaskForm(store, {
    onCreated: (task) => {
      window.location.hash = routeHref("task", task.id);
    },
    onCancel: () => {
      window.location.hash = routeHref("work", "", "tasks");
    },
  });
  const { node } = screenOf("New task", back, note, taskForm.form);
  return {
    node,
    render: () => {
      taskForm.refresh();
      showNeedsProject(note, store);
    },
    stop: () => {},
  };
}

export function createMobileNewRoom(store: Store): MobileNew {
  const back = { to: "War rooms", href: routeHref("rooms") };
  const roomForm = createRoomForm(store, {
    personaId: "",
    onOpened: (room) => {
      window.location.hash = routeHref("room", room.id);
    },
    onCancel: () => {
      window.location.hash = routeHref("rooms");
    },
  });
  const { node } = screenOf("Open a war room", back, roomForm.form);
  return { node, render: roomForm.fill, stop: () => {} };
}

export function createMobileNewPerson(store: Store): MobileNew {
  const back = { to: "Floor", href: routeHref("floor") };
  const personaForm = createPersonaForm(store, {
    ended: () => {},
    heading: false,
    added: (persona) => {
      window.location.hash = routeHref("person", persona.id);
    },
  });
  const { node } = screenOf("Add a persona", back, personaForm.root);
  return { node, render: personaForm.render, stop: () => {} };
}

export function createMobileNewProject(store: Store): MobileNew {
  const back = { to: "Projects", href: routeHref("projects") };
  const projectForm = createProjectForm(
    store,
    (project, missed) => {
      if (missed === "") window.location.hash = routeHref("project", project.id);
    },
    false,
    (id) => routeHref("project", id),
  );
  const { node } = screenOf("Add a project", back, projectForm.form);
  return { node, render: projectForm.render, stop: () => {} };
}

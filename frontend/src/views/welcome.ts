import { closeFirstRun, isSessionEnded, messageOf, setTeamRuntime, submitGoal, type Goal } from "../api.ts";
import { APP_NAME, tabTitle } from "../format.ts";
import { personaBust } from "../bust.ts";
import { allDone, canContinue, emptyGoalText, entryStep, exampleGoals, firstGoal, fixText, nextOf, previousOf, showsLoginNote, startBlock, stepCount, stepLabels, stepStates, steps, stepTitle, summaryOf, teamHiringDoneText, teamStartsSmallText, useForEveryone, waitText, type SetupFacts, type Step } from "../firstrunmodel.ts";
import { runtimeChoice, runtimeKinds, runtimeLabel } from "../runtimemodel.ts";
import { announce, chip, fillSelect, h, keepFocus, sendsOnEnter } from "../dom.ts";
import { firstLine, goalStateLabel, goalStateTone } from "../goalmodel.ts";
import { onceKey } from "../idempotency.ts";
import { hrefOf } from "../router.ts";
import { movedEveryoneText } from "../settingsmodel.ts";
import { rootFacts } from "../rootsmodel.ts";
import type { Store } from "../store.ts";
import { planningNote } from "../threadmodel.ts";
import { createRuntimeBlock } from "./runtimeblock.ts";
import { createProjectForm } from "./projectform.ts";
import { goalFailure } from "./shared.ts";
import { stepper, toast } from "./ui.ts";

type Body = { nodes: (Node | string)[]; render: () => void };
type Mounted = { stop: () => void; focusHeading: () => void };

const go = (href: string) => void (window.location.hash = href);

const lead = (...text: (Node | string)[]): HTMLElement => h("p", { class: "lede" }, ...text);

function keepName(text: string): (Node | string)[] {
  const at = text.indexOf(APP_NAME);
  return at < 0 ? [text] : [text.slice(0, at), h("span", { class: "nowrap" }, APP_NAME), text.slice(at + APP_NAME.length)];
}

const stepLink = (step: Step): HTMLElement => h("a", { href: hrefOf.welcome(step) }, fixText[step]);

function mountStep(host: HTMLElement, store: Store, step: Step): Mounted {
  const facts = (): SetupFacts => store.setupFacts;
  const hostLabel = () => (store.hostId() === "" ? "the host" : store.hostName());
  const hostSentence = () => store.hostName();
  const title = h("h1", { tabindex: -1 });
  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const back = h("button", { type: "button", class: "quiet" }, "Back");
  const next = h("button", { type: "button", class: "primary step-next" }, "Continue");
  const skipStep = h("button", { type: "button", class: "quiet" }, "Skip this step");
  const skipSetup = h("button", { type: "button", class: "quiet" }, "Skip setup");
  const wait = h("span", { class: "hint step-wait", hidden: true }, waitText[step] ?? "");
  let closing = false;

  async function close(how: "finished" | "skipped") {
    closing = true;
    render();
    problem.hidden = true;
    try {
      if (facts().state === "open") {
        store.setFirstRun((await closeFirstRun(how)).state);
        announce(how === "finished" ? "Setup is done." : "Setup closed. Open it again from Setup guide.");
      }
      go(hrefOf.floor);
    } catch (error) {
      problem.textContent = messageOf(error);
      problem.hidden = false;
    }
    closing = false;
    render();
  }

  const previous = previousOf(step);
  const following = nextOf(step);
  back.addEventListener("click", () => previous && go(hrefOf.welcome(previous)));
  const agentToUse = (): string | undefined => (step === "runtime" ? useForEveryone(facts())[0] : undefined);

  async function advance() {
    const kind = agentToUse();
    if (kind !== undefined) {
      closing = true;
      render();
      problem.hidden = true;
      try {
        await setTeamRuntime(kind);
      } catch (error) {
        if (isSessionEnded(error)) throw error;
        problem.textContent = messageOf(error);
        problem.hidden = false;
        closing = false;
        render();
        return;
      }
      closing = false;
    }
    if (following) go(hrefOf.welcome(following));
    else void close(allDone(facts()) ? "finished" : "skipped");
  }

  next.addEventListener("click", () => void advance());
  skipStep.addEventListener("click", () => following && go(hrefOf.welcome(following)));
  skipSetup.addEventListener("click", () => void close("skipped"));

  function welcomeBody(): Body {
    const parts = lead();
    return {
      nodes: [
        lead(`Silly-Cone Valley is a team of AI personas that work on your repositories and folders while you watch from a floor plan. Each persona works as a ${runtimeChoice()} session, in its own git worktree of a repository or in place in a folder. The app pushes only after you approve, and each session runs as you, with your own git access.`),
        parts,
      ],
      render() {
        parts.textContent = `Setup has three short parts: check that ${runtimeChoice()} works, add a project, and give ${hostLabel()} a first goal. You can skip it at any point and open it again from Setup guide.`;
      },
    };
  }

  function runtimeBody(): Body {
    const intro = lead();
    const blocks = runtimeKinds.map((kind) => createRuntimeBlock(store, kind, () => next.focus(), { heading: "h3" }));
    const moves = h("div", { class: "actions" });
    const moved = h("p", { class: "hint", role: "status" });
    let shownMoves = "";
    let moving = false;
    const move = async (kind: string) => {
      if (moving) return;
      moving = true;
      moved.textContent = "Moving everyone…";
      try {
        const done = await setTeamRuntime(kind);
        moved.textContent = movedEveryoneText(done.runtime, done.moved);
      } catch (error) {
        if (isSessionEnded(error)) throw error;
        moved.textContent = messageOf(error);
      } finally {
        moving = false;
      }
    };
    return {
      nodes: [intro, moves, moved, ...blocks.map((block) => block.node)],
      render() {
        const offered = useForEveryone(facts());
        if (offered.join() !== shownMoves) {
          shownMoves = offered.join();
          moves.replaceChildren(...offered.map((kind) => h("button", { type: "button", onclick: () => void move(kind) }, `Use ${runtimeLabel(kind)} for everyone`)));
        }
        intro.textContent = `Silly-Cone Valley uses the ${runtimeChoice()} you have installed and signed in to. One of them is enough.${showsLoginNote(facts()) ? " It never handles your login." : ""}`;
        for (const block of blocks) block.render();
      },
    };
  }

  function projectBody(): Body {
    const added = h("dl", { class: "facts" });
    const missed = h("p", { class: "hint", id: "welcome-root-missed", hidden: true });
    const form = createProjectForm(store, (project, text) => {
      missed.replaceChildren(...(text === "" ? [] : [text, " ", h("a", { href: hrefOf.project(project.id) }, "Add it on the project's page")]));
      missed.hidden = text === "";
      next.focus();
    }, false);
    const intro = lead("A project is one or more git repositories or folders on this computer. Nothing in a plain folder is ever pushed.");
    let shown = "";
    return {
      nodes: [intro, added, missed, form.form],
      render() {
        form.render();
        const projects = facts().projects;
        form.form.hidden = projects.length > 0;
        added.hidden = projects.length === 0;
        const signature = JSON.stringify(projects);
        if (signature === shown) return;
        shown = signature;
        added.replaceChildren(
          ...projects.flatMap((project) => [
            h("dt", {}, "Name"),
            h("dd", {}, project.name),
            ...rootFacts(project).flatMap((fact) => [h("dt", {}, fact.label), h("dd", fact.mono ? { class: "mono" } : {}, fact.value)]),
          ]),
        );
      },
    };
  }

  function hostBody(): Body {
    const attempt = onceKey();
    let submitting = false;
    let shown = "";
    let reasonShown = "";
    const text = h("textarea", { id: "first-goal", name: "brief", rows: 4, required: true, "aria-describedby": "first-goal-help first-goal-reason first-goal-error", placeholder: exampleGoals[0] });
    const projectLabel = h("label", { class: "field-label", for: "first-goal-project" }, "Project");
    const project = h("select", { id: "first-goal-project", name: "project" });
    const start = h("button", { type: "submit", class: "primary", "aria-describedby": "first-goal-reason" }, "Start goal");
    const reason = h("span", { class: "hint", id: "first-goal-reason" });
    const error = h("p", { class: "field-error", id: "first-goal-error", role: "alert", hidden: true });
    const examples = h(
      "ul",
      { class: "examples", "aria-label": "Example goals" },
      ...exampleGoals.map((example) => {
        const pick = h("button", { type: "button" }, example);
        pick.addEventListener("click", () => {
          text.value = example;
          text.focus();
        });
        return h("li", {}, pick);
      }),
    );
    const form = h(
      "form",
      { class: "start", novalidate: true },
      projectLabel,
      project,
      h("label", { class: "field-label", for: "first-goal" }, "Your first goal"),
      text,
      h("p", { class: "hint", id: "first-goal-help" }, "Say what you want and how you will know it works. Nothing runs until you approve the plan. Enter starts it, Shift Enter adds a line."),
      h("p", { class: "field-label example-label" }, "Or start from an example"),
      examples,
      error,
      h("div", { class: "actions" }, start, reason),
    );
    const started = h("div", { class: "started" });

    async function startGoal() {
      if (start.disabled) return;
      error.hidden = true;
      text.removeAttribute("aria-invalid");
      const brief = text.value.trim();
      if (brief === "") {
        error.textContent = emptyGoalText(hostLabel());
        error.hidden = false;
        text.setAttribute("aria-invalid", "true");
        text.focus();
        return;
      }
      submitting = true;
      renderForm();
      try {
        await submitGoal(project.value, brief, attempt.for(JSON.stringify([project.value, brief])));
        attempt.done();
        await store.refreshGoals();
        toast(`Goal started. ${hostSentence()} is planning it.`);
        submitting = false;
        renderForm();
        next.focus();
        return;
      } catch (failure) {
        error.textContent = goalFailure(failure);
        error.hidden = false;
        text.setAttribute("aria-invalid", "true");
        text.focus();
      }
      submitting = false;
      renderForm();
    }

    form.addEventListener("submit", (event) => {
      event.preventDefault();
      void startGoal();
    });
    text.addEventListener("keydown", (event) => {
      if (!sendsOnEnter(event)) return;
      event.preventDefault();
      void startGoal();
    });

    function renderReason(block: ReturnType<typeof startBlock>) {
      const key = JSON.stringify([block, hostSentence()]);
      if (key === reasonShown) return;
      reasonShown = key;
      reason.replaceChildren(...(block.text === "" ? [] : [block.text, ...(block.fix === null ? [] : [" ", stepLink(block.fix)])]));
    }

    function renderForm() {
      const current = facts();
      const goal = firstGoal(current);
      form.hidden = goal !== undefined;
      started.hidden = goal === undefined;
      const block = startBlock(current, hostSentence(), store.can("goal.submit"));
      start.disabled = submitting || block.text !== "";
      renderReason(block);
      fillSelect(project, current.projects.map((p) => ({ value: p.id, label: p.name })));
      projectLabel.hidden = project.hidden = current.projects.length < 2;
      const signature = JSON.stringify([goal?.id, goal?.state, goal?.plan_wait, goal?.problem, hostSentence()]);
      if (signature === shown) return;
      shown = signature;
      keepFocus(started, () => started.replaceChildren(...(goal === undefined ? [] : startedNodes(goal))));
    }

    function startedNodes(goal: Goal): HTMLElement[] {
      const planning = planningNote(goal, hostSentence());
      return [
        h("p", {}, h("strong", {}, "Goal started: "), firstLine(goal.brief)),
        h("p", { class: "chips" }, chip(goalStateLabel(goal), goalStateTone(goal))),
        planning ? h("p", { class: "hint" }, `${planning.title}. ${planning.text}`) : null,
        goal.problem !== "" && goal.state === "planning" ? h("p", { class: "field-error" }, goal.problem) : null,
        h("p", {}, h("a", { href: hrefOf.goal(goal.id) }, "Open the goal"), " or ", h("a", { href: hrefOf.persona(store.hostId()) }, `see it in ${hostLabel()}'s conversation`), "."),
      ].filter((node) => node !== null);
    }

    const intro = h("div", { class: "host-intro" });
    let introShown = "";

    function renderIntro() {
      const id = store.hostId();
      const key = `${id}|${JSON.stringify(store.personaOf(id)?.look ?? null)}`;
      if (introShown === key) return;
      introShown = key;
      if (id === "") return intro.replaceChildren();
      intro.replaceChildren(personaBust(store.personaOf(id) ?? { id }, "xl", "idle"), lead(`${hostSentence()} is the host. Tell ${hostLabel()} what you want done, and ${hostLabel()} proposes a plan of tasks for you to approve. Builders then work on the tasks side by side and a reviewer reads each one, once they are hired.`));
    }

    const small = lead();
    return {
      nodes: [intro, small, form, started],
      render() {
        small.textContent = teamStartsSmallText(hostSentence());
        renderIntro();
        renderForm();
      },
    };
  }

  function doneBody(): Body {
    const lines = h("ul", { class: "setup-summary" });
    const intro = lead();
    const goalLink = h("p", { class: "hint" });
    const hiring = h("p", { class: "hint" });
    let shown = "";
    return {
      nodes: [intro, lines, hiring, goalLink, h("p", { class: "hint" }, "Open this guide again any time from Setup guide in the menu.")],
      render() {
        const current = facts();
        hiring.textContent = teamHiringDoneText(hostLabel());
        const signature = JSON.stringify([summaryOf(current), allDone(current), hostLabel(), store.hostId()]);
        if (signature === shown) return;
        shown = signature;
        intro.textContent = allDone(current) ? `Everything is in place. Your goal is with ${hostLabel()}, who turns it into a plan for you to approve.` : "Some parts are still open. You can finish them any time.";
        lines.replaceChildren(
          ...summaryOf(current).map((line) =>
            h("li", {}, h("strong", {}, `${line.label}: `), chip(line.done ? "Done" : "Not done", line.done ? "ok" : "idle"), " ", line.text, ...(line.fix === null ? [] : [" ", stepLink(line.fix)])),
          ),
        );
        goalLink.replaceChildren(...(current.goals.length > 0 ? ["The plan appears in ", h("a", { href: hrefOf.persona(store.hostId()) }, `${hostLabel()}'s conversation`), " when it is ready for you."] : []));
      },
    };
  }

  const bodies: Record<Step, () => Body> = { welcome: welcomeBody, runtime: runtimeBody, project: projectBody, host: hostBody, done: doneBody };
  const body = bodies[step]();

  const footer = h("div", { class: "step-bar" }, back, skipSetup, skipStep, wait, next);
  const progress = h("div", { class: "step-progress" });
  host.append(h("div", { class: "guide" }, progress, title, ...body.nodes, problem, footer));

  const states = stepStates(step);
  progress.replaceChildren(h("p", { class: "hint step-count" }, stepCount(step)), stepper("Setup steps", steps.map((each, index) => ({ label: stepLabels[each], state: states[index] }))));

  function render() {
    const current = facts();
    const heading = stepTitle(step, hostLabel(), current);
    if (title.textContent !== heading) title.replaceChildren(...keepName(heading));
    document.title = tabTitle(heading);
    body.render();
    back.hidden = previous === null;
    skipSetup.hidden = step === "done";
    const ready = canContinue(step, current);
    const agent = agentToUse();
    next.textContent = following === null ? "Go to the Floor" : agent === undefined ? "Continue" : `Use ${runtimeLabel(agent)} and continue`;
    next.disabled = closing || (following !== null && !ready);
    wait.hidden = following === null || ready || wait.textContent === "";
    skipStep.hidden = ready || (step !== "project" && step !== "host");
    skipSetup.disabled = closing;
  }

  render();
  return { stop: store.subscribe(render), focusHeading: () => title.focus({ preventScroll: true }) };
}

export function mountWelcome(host: HTMLElement, store: Store, requested: Step | null): () => void {
  let step = mountStep(host, store, requested ?? "welcome");
  let stopWatching = () => {};
  if (requested === null) {
    const resolve = () => {
      const current = store.setupFacts;
      if (!current.loaded) return;
      stopWatching();
      const entry = entryStep(current);
      if (entry === "welcome") return;
      step.stop();
      host.replaceChildren();
      step = mountStep(host, store, entry);
      step.focusHeading();
    };
    stopWatching = store.subscribe(resolve);
    resolve();
  }
  return () => {
    stopWatching();
    step.stop();
  };
}

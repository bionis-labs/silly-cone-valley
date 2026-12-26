import { ApiError, fetchSchedules, isGone, messageOf, previewSchedule, saveSchedule } from "../api.ts";
import { announce, bdi, fillSelect, h, settleFocus, type Child } from "../dom.ts";
import { tabTitle, visible } from "../format.ts";
import { onceKey } from "../idempotency.ts";
import { guardLeaving } from "../leaveguard.ts";
import { hrefOf } from "../router.ts";
import {
  definitionOf, draftOf, draftProblem, measureOptions, newRule, operatorOptions, previewOf, problemText, readingWords, readsField, readsWithin, scheduleGoneText, repeatOptions, weekDays,
  type Problem, type RuleDraft, type ScheduleAction, type ScheduleDraft, type ScheduleMatch, type ScheduleMeasure, type ScheduleOperator, type ScheduleRepeat,
} from "../schedulesmodel.ts";
import type { Store } from "../store.ts";
import { openFilePicker } from "./folderpicker.ts";
import { pageHead } from "./pagehead.ts";
import { alertBox, skeleton, toast } from "./ui.ts";

const MAX_RULES = 20;

type Control = HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement;
type Slot = { control: HTMLElement; error: HTMLElement };

function slot(id: string, label: string, control: Control, className = "", beside: Child = null): Slot & { node: HTMLElement } {
  control.setAttribute("id", id);
  const error = h("p", { class: "field-error", id: `${id}-error`, hidden: true });
  const node = h(
    "div",
    { class: `schedule-field ${className}`.trim() },
    h("label", { class: "field-label", for: id }, label),
    beside === null ? control : h("div", { class: "schedule-beside" }, control, beside),
    error,
  );
  return { node, control, error };
}

function choices(name: string, legend: string, options: readonly { value: string; label: string }[], type: "radio" | "checkbox" = "radio") {
  const inputs = options.map((option) => h("input", { type, name, value: option.value, id: `${name}-${option.value}` }));
  const error = h("p", { class: "field-error schedule-wide", id: `${name}-error`, hidden: true });
  const node = h(
    "fieldset",
    { class: "choices seg" },
    h("legend", { class: "field-label" }, legend),
    ...options.map((option, i) => h("label", { class: "choice", for: `${name}-${option.value}` }, inputs[i]!, option.label)),
    error,
  );
  return {
    node,
    inputs,
    error,
    control: inputs[0]!,
    get value() {
      return inputs.find((input) => input.checked)?.value ?? "";
    },
    set(values: readonly string[]) {
      for (const input of inputs) input.checked = values.includes(input.value);
    },
    get values() {
      return inputs.filter((input) => input.checked).map((input) => input.value);
    },
  };
}

function ruleRow(key: number, rule: RuleDraft, remove: (row: RuleRow) => void) {
  const id = (part: string) => `schedule-rule-${key}-${part}`;
  const measure = h("select", {});
  fillSelect(measure, measureOptions);
  measure.value = rule.measure;
  const field = h("input", { type: "text", autocomplete: "off", spellcheck: "false", placeholder: "duration_ms", dir: "auto" });
  field.value = rule.field;
  const minus = h("input", { type: "text", autocomplete: "off", spellcheck: "false", dir: "auto" });
  minus.value = rule.minus;
  const where = h("input", { type: "text", autocomplete: "off", spellcheck: "false", placeholder: "level=error", dir: "auto" });
  where.value = rule.where;
  const within = h("input", { type: "number", min: "1", step: "1", inputmode: "numeric", placeholder: "All" });
  within.value = rule.within;
  const operator = h("select", {});
  fillSelect(operator, operatorOptions);
  operator.value = rule.operator;
  const number = h("input", { type: "number", step: "any" });
  number.value = rule.number;
  const unit = h("span", { class: "schedule-unit" }, "seconds");
  const fields = {
    measure: slot(id("measure"), "Measure", measure, "is-measure"),
    field: slot(id("field"), "Field", field, "is-field"),
    minus: slot(id("minus"), "Minus field", minus, "is-field"),
    where: slot(id("where"), "Only lines with", where, "is-where"),
    within: slot(id("within"), "In the last minutes", within, "is-within"),
    operator: slot(id("operator"), "Holds when", operator, "is-operator"),
    number: slot(id("number"), "Number", number, "is-number", unit),
  };
  const reading = h("p", { class: "schedule-reading", dir: "auto" });
  const drop = h("button", { type: "button", class: "quiet", id: id("remove") }, "Remove rule");
  const legend = h("legend", { class: "visually-hidden" });
  const node = h(
    "fieldset",
    { class: "schedule-rule" },
    legend,
    h("div", { class: "schedule-rule-fields" }, fields.measure.node, fields.field.node, fields.minus.node, fields.where.node, h("div", { class: "schedule-condition" }, fields.within.node, fields.operator.node, fields.number.node)),
    h("div", { class: "schedule-rule-end" }, reading, drop),
  );
  const row = {
    node,
    fields,
    reading,
    drop,
    measure,
    name(index: number) {
      legend.textContent = `Rule ${index + 1}`;
      drop.setAttribute("aria-label", `Remove rule ${index + 1}`);
    },
    paint() {
      const chosen = measure.value as ScheduleMeasure;
      fields.field.node.hidden = fields.minus.node.hidden = !readsField(chosen);
      fields.within.node.hidden = !readsWithin(chosen);
      unit.hidden = chosen !== "silence";
    },
    draft: (): RuleDraft => ({
      measure: measure.value as ScheduleMeasure, field: field.value, minus: minus.value, where: where.value, within: within.validity?.badInput ? "?" : within.value, operator: operator.value as ScheduleOperator, number: number.value,
    }),
  };
  drop.addEventListener("click", () => remove(row));
  measure.addEventListener("change", row.paint);
  row.paint();
  return row;
}

type RuleRow = ReturnType<typeof ruleRow>;

type ScheduleFormEnv = { start: ScheduleDraft; signalsFolder: string; asOf: number; saved: (name: string) => void; reload: () => void };

function scheduleForm(store: Store, id: string, { start, signalsFolder, asOf, saved, reload }: ScheduleFormEnv) {
  let made = 0;
  let checking = 0;
  let saving = false;
  let left = false;
  let closed = false;
  let elsewhere = "";
  let watching = start.watch;
  let rows: RuleRow[] = [];
  const saveKey = onceKey();

  const name = h("input", { type: "text", maxlength: "80", autocomplete: "off", dir: "auto" });
  name.value = start.name;
  const nameSlot = slot("schedule-name", "Name", name);

  const cadence = choices("schedule-cadence", "When", [{ value: "at", label: "On days at a time" }, { value: "every", label: "Every few minutes" }]);
  cadence.set([start.cadence]);
  const days = choices("schedule-days", "Days", weekDays.map((day) => ({ value: day.value, label: day.short })), "checkbox");
  days.set(start.days);
  const time = h("input", { type: "time" });
  time.value = start.time;
  const timeSlot = slot("schedule-time", "Time", time, "is-time");
  const every = h("input", { type: "number", min: "1", max: "1440", step: "1", inputmode: "numeric" });
  every.value = start.every;
  const everySlot = slot("schedule-every", "Minutes", every, "is-time");
  const atRow = h("div", { class: "schedule-line" }, days.node, timeSlot.node);

  const path = h("input", { type: "text", autocomplete: "off", spellcheck: "false", class: "mono", placeholder: `${signalsFolder}/errors.jsonl`, dir: "auto" });
  path.value = start.path;
  const showPathEnd = () => {
    path.title = path.value;
    setTimeout(() => (path.scrollLeft = path.scrollWidth));
  };
  path.addEventListener("blur", showPathEnd);
  path.addEventListener("input", () => (path.title = path.value));
  const browse = h("button", { type: "button", id: "schedule-browse" }, "Browse");
  const pathSlot = slot("schedule-path", "File", path, "", browse);
  const ruleList = h("div", { class: "schedule-rules" });
  const rulesError = h("p", { class: "field-error", id: "schedule-rules-error", hidden: true });
  const addRule = h("button", { type: "button", id: "schedule-add-rule" }, "Add rule");
  const match = choices("schedule-match", "Runs when", [{ value: "all", label: "All rules hold" }, { value: "any", label: "Any rule holds" }]);
  match.set([start.match]);
  const repeat = h("select", {});
  const repeatSlot = slot("schedule-repeat", "Again", repeat, "is-repeat");
  const pause = h("input", { type: "number", min: "1", max: "1000", step: "1", inputmode: "numeric" });
  pause.value = start.pause;
  const pauseSlot = slot("schedule-pause", "Checks to skip", pause, "is-time");
  const check = h("button", { type: "button", id: "schedule-check" }, "Check now");
  const checked = h("p", { class: "schedule-checked", role: "status" });
  const unwatch = h("button", { type: "button", class: "quiet", id: "schedule-unwatch" }, "Stop watching a file");
  const watchButton = h("button", { type: "button", id: "schedule-watch" }, "Watch a file");
  const watchBox = h(
    "fieldset",
    { class: "panel schedule-watch" },
    h("legend", { class: "visually-hidden" }, "Watched file"),
    pathSlot.node,
    ruleList,
    rulesError,
    h("div", { class: "schedule-line" }, addRule),
    match.node,
    h("div", { class: "schedule-line" }, repeatSlot.node, pauseSlot.node),
    h("div", { class: "schedule-check" }, check, checked, unwatch),
  );

  const action = choices("schedule-action", "What to do", [{ value: "tell", label: "Tell the host" }, { value: "goal", label: "Start a goal" }]);
  action.set([start.action]);
  const project = h("select", {});
  const projectSlot = slot("schedule-project", "Project", project, "is-repeat");
  const instructions = h("textarea", { rows: "5", maxlength: "20000", dir: "auto" });
  instructions.value = start.instructions;
  const instructionsSlot = slot("schedule-instructions", "Instructions", instructions);

  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const save = h("button", { type: "submit", class: "primary", id: "schedule-save" }, "Save schedule");
  const cancel = h("a", { class: "link-button quiet", id: "schedule-cancel", href: hrefOf.schedules }, "Cancel");
  const actions = h("div", { class: "actions" }, save, cancel);
  const keep = h("button", { type: "button", id: "schedule-keep", class: "quiet" }, "Keep editing");
  const discard = h("button", { type: "button", id: "schedule-discard", class: "danger" }, "Discard changes");
  const leave = h("div", { class: "actions", role: "group", "aria-labelledby": "schedule-leave", hidden: true }, h("p", { id: "schedule-leave", class: "schedule-ask" }, "Discard your changes?"), keep, discard);

  const changedText = h("span", {});
  const reloadButton = h("button", { type: "button", id: "schedule-reload" }, "Reload");
  const changed = h("p", { class: "banner schedule-changed", hidden: true }, changedText, reloadButton);
  reloadButton.addEventListener("click", reload);
  const fields = [
    nameSlot.node,
    h("div", { class: "schedule-group" }, cadence.node, atRow, everySlot.node),
    h("div", { class: "schedule-group" }, h("div", { class: "schedule-line" }, watchButton), watchBox),
    h("div", { class: "schedule-group" }, action.node, projectSlot.node),
    instructionsSlot.node,
  ];

  const form = h(
    "form",
    { class: "schedule-form", novalidate: true, "aria-label": "Schedule" },
    ...fields,
    changed,
    problem,
    actions,
    leave,
  );

  const draft = (): ScheduleDraft => ({
    name: name.value, cadence: cadence.value as "at" | "every", every: every.value, days: days.values, time: time.value,
    watch: watching, path: path.value, rules: rows.map((row) => row.draft()), match: match.value as ScheduleMatch, repeat: repeat.value as ScheduleRepeat, pause: pause.value,
    action: action.value as ScheduleAction, project: project.value, instructions: instructions.value,
  });

  function paintRepeat(wanted: string) {
    const options = repeatOptions(action.value as ScheduleAction);
    fillSelect(repeat, options);
    repeat.value = options.some((option) => option.value === wanted) ? wanted : "once";
  }

  function paintProjects() {
    const projects = store.board?.projects ?? [];
    const wanted = project.value || start.project || (projects[0]?.id ?? "");
    fillSelect(project, projects.length === 0 ? [{ value: "", label: "No projects yet" }] : projects.map((each) => ({ value: each.id, label: visible(each.name) })));
    project.value = wanted;
  }

  function paint() {
    const often = cadence.value === "every";
    atRow.hidden = often;
    everySlot.node.hidden = !often;
    watchBox.hidden = !watching;
    watchButton.hidden = watching;
    projectSlot.node.hidden = action.value !== "goal";
    pauseSlot.node.hidden = repeat.value !== "pause";
    match.node.hidden = rows.length < 2;
    addRule.disabled = rows.length >= MAX_RULES;
    rows.forEach((row, i) => {
      row.name(i);
      row.drop.hidden = rows.length < 2;
    });
  }

  function forgetReadings() {
    checking++;
    checked.textContent = "";
    for (const row of rows) row.reading.textContent = "";
  }

  function addRow(rule: RuleDraft): RuleRow {
    const row = ruleRow(++made, rule, (gone) => {
      const at = rows.indexOf(gone);
      rows = rows.filter((each) => each !== gone);
      gone.node.remove();
      forgetReadings();
      paint();
      rows[Math.min(at, rows.length - 1)]!.measure.focus();
    });
    rows.push(row);
    ruleList.append(row.node);
    return row;
  }

  function slotOf(field: string): Slot | null {
    const rule = /^rules\[(\d+)\]\.([a-z]+)$/.exec(field);
    if (rule) return (rows[Number(rule[1])]?.fields as Record<string, Slot> | undefined)?.[rule[2]!] ?? null;
    const known: Record<string, Slot> = {
      name: nameSlot, instructions: instructionsSlot, action, project: projectSlot, every: everySlot, days, time: timeSlot, path: pathSlot,
      rules: { control: addRule, error: rulesError }, match, repeat: repeatSlot, pause: pauseSlot,
    };
    return known[field] ?? null;
  }

  let marked: Slot | null = null;

  function clearProblem() {
    problem.hidden = true;
    problem.textContent = "";
    if (marked === null) return;
    marked.error.hidden = true;
    marked.error.textContent = "";
    marked.control.removeAttribute("aria-invalid");
    marked.control.removeAttribute("aria-describedby");
    marked = null;
  }

  function show({ field, message }: Problem) {
    clearProblem();
    marked = slotOf(field);
    const target = marked?.error ?? problem;
    target.textContent = message;
    target.hidden = false;
    if (marked === null) return announce(message);
    marked.control.setAttribute("aria-invalid", "true");
    marked.control.setAttribute("aria-describedby", marked.error.id);
    marked.control.focus();
    announce(message);
  }

  function showElsewhere() {
    const text = elsewhere === "schedule.removed" ? scheduleGoneText : "This schedule was changed elsewhere. Saving keeps your version.";
    if (elsewhere === "") return;
    changedText.textContent = text;
    changed.hidden = false;
    announce(text);
  }

  function lock(on: boolean) {
    saving = on;
    for (const node of fields) node.inert = on;
    if (on) {
      save.setAttribute("aria-busy", "true");
      save.setAttribute("aria-disabled", "true");
    } else {
      save.removeAttribute("aria-busy");
      save.removeAttribute("aria-disabled");
    }
  }

  const refused = (error: unknown): Problem =>
    error instanceof ApiError && error.code === "invalid" ? { field: error.field ?? "", message: problemText(error.message) } : { field: "", message: messageOf(error) };

  async function checkNow() {
    const current = draft();
    const local = draftProblem(current, "watch");
    if (local) return show(local);
    clearProblem();
    forgetReadings();
    const ticket = checking;
    check.setAttribute("aria-busy", "true");
    checked.textContent = "Checking…";
    const preview = previewOf(current);
    try {
      const reading = await previewSchedule(preview);
      if (ticket !== checking) return;
      rows.forEach((row, i) => {
        const read = reading.rules[i];
        row.reading.textContent = read ? readingWords(preview.rules![i]!, read) : "";
        row.reading.dataset.holds = String(read?.holds ?? false);
      });
      const skipped = reading.skipped > 0 ? `, ${reading.skipped} skipped` : "";
      checked.textContent = `${reading.holds ? "Would run" : "Would not run"}. ${reading.lines === 1 ? "1 line" : `${reading.lines} lines`} read${skipped}.`;
    } catch (error) {
      if (ticket !== checking) return;
      checked.textContent = "";
      show(refused(error));
    } finally {
      check.removeAttribute("aria-busy");
    }
  }

  async function submit() {
    if (saving) return;
    const current = draft();
    const local = draftProblem(current);
    if (local) return show(local);
    clearProblem();
    const definition = definitionOf(current);
    const sent = JSON.stringify(draft());
    lock(true);
    try {
      await saveSchedule(id, definition, saveKey.for(JSON.stringify([id, definition])));
    } catch (error) {
      lock(false);
      if (closed) return;
      if (id !== "" && isGone(error)) elsewhere = "schedule.removed";
      else show(refused(error));
      showElsewhere();
      return;
    }
    saveKey.done();
    lock(false);
    if (closed) return;
    left = true;
    baseline = sent;
    saved(definition.name);
  }

  for (const rule of start.rules) addRow(rule);
  paintRepeat(start.repeat);
  paintProjects();
  paint();
  let baseline = JSON.stringify(draft());

  function refreshProjects() {
    const before = project.value;
    paintProjects();
    const kept = JSON.parse(baseline) as ScheduleDraft;
    if (project.value !== before && kept.project === before) baseline = JSON.stringify({ ...kept, project: project.value });
  }

  const stopEvents = store.onEvent((event) => {
    if ((event.type !== "schedule.saved" && event.type !== "schedule.removed") || event.data.schedule_id !== id || event.seq <= asOf || left) return;
    elsewhere = event.type;
    if (!saving) showElsewhere();
  });

  let heading = "";
  const removeGuard = guardLeaving((to) => {
    if (JSON.stringify(draft()) === baseline) return true;
    heading = to;
    leave.hidden = false;
    actions.hidden = true;
    keep.focus();
    return false;
  });
  keep.addEventListener("click", () => {
    leave.hidden = true;
    actions.hidden = false;
    save.focus();
  });
  discard.addEventListener("click", () => {
    baseline = JSON.stringify(draft());
    window.location.hash = heading;
  });

  form.addEventListener("submit", (event) => {
    event.preventDefault();
    void submit();
  });
  form.addEventListener("input", (event) => {
    const target = event.target as HTMLElement;
    if (marked !== null && (target === marked.control || marked.control.getAttribute("name") === target.getAttribute("name") && target.getAttribute("name") !== null)) clearProblem();
    if (watchBox.contains(target)) forgetReadings();
  });
  form.addEventListener("change", (event) => {
    if (watchBox.contains(event.target as HTMLElement)) forgetReadings();
    if (action.inputs.includes(event.target as HTMLInputElement)) paintRepeat(repeat.value);
    paint();
  });
  watchButton.addEventListener("click", () => {
    watching = true;
    paint();
    path.focus();
  });
  unwatch.addEventListener("click", () => {
    watching = false;
    clearProblem();
    forgetReadings();
    paint();
    watchButton.focus();
  });
  addRule.addEventListener("click", () => {
    const row = addRow(newRule());
    forgetReadings();
    paint();
    row.measure.focus();
  });
  check.addEventListener("click", () => void checkNow());
  browse.addEventListener("click", () => {
    const from = path.value.includes("/") ? path.value.slice(0, path.value.lastIndexOf("/")) : signalsFolder;
    void openFilePicker(from, browse, true).then((items) => {
      if (items === null) return;
      path.value = items[0]!.path ?? "";
      showPathEnd();
      clearProblem();
      forgetReadings();
    });
  });

  return {
    node: form,
    refreshProjects,
    showPathEnd,
    close() {
      closed = true;
      stopEvents();
      removeGuard();
    },
    focus: () => name.focus(),
  };
}

export function mountScheduleForm(host: HTMLElement, store: Store, id: string): () => void {
  const fresh = id === "";
  const head = pageHead({ title: fresh ? "New schedule" : "Loading…", kind: "record", crumb: [h("a", { href: hrefOf.schedules }, "Schedules")] });
  const body = h("div", {}, skeleton(4, "Loading the schedule"));
  host.append(...head.nodes, body);
  if (fresh) document.title = tabTitle("New schedule");
  window.scrollTo(0, 0);
  let closed = false;
  let form: ReturnType<typeof scheduleForm> | null = null;

  async function load() {
    try {
      const list = await fetchSchedules();
      if (closed) return;
      const schedule = list.schedules.find((each) => each.id === id) ?? null;
      if (!fresh && schedule === null) {
        head.title.textContent = "Schedule not found";
        body.replaceChildren(h("p", { class: "lede" }, "That schedule does not exist. ", h("a", { href: hrefOf.schedules }, "Open Schedules"), "."));
        return;
      }
      if (schedule) {
        head.title.replaceChildren(bdi(visible(schedule.name)));
        document.title = tabTitle(visible(schedule.name));
      }
      form = scheduleForm(store, id, {
        start: draftOf(schedule),
        signalsFolder: list.signals_folder,
        asOf: list.as_of_seq,
        saved: (name) => {
          toast(`Saved ${visible(name)}.`);
          window.location.hash = hrefOf.schedules;
        },
        reload,
      });
      body.replaceChildren(form.node);
      form.showPathEnd();
      settleFocus(head.title, host);
    } catch (error) {
      if (closed) return;
      const retry = h("button", { type: "button" }, "Try again");
      retry.addEventListener("click", () => void load());
      if (!fresh) head.title.textContent = "Could not load the schedule";
      body.replaceChildren(alertBox("danger", "Could not load the schedule", messageOf(error), retry));
    }
  }

  function reload() {
    form?.close();
    form = null;
    body.replaceChildren(skeleton(4, "Loading the schedule"));
    void load();
  }

  const stopStore = store.subscribe(() => form?.refreshProjects());
  void load();
  return () => {
    closed = true;
    form?.close();
    stopStore();
  };
}

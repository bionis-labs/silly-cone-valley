export function runInPlace(button: HTMLElement, problem: HTMLElement, action: () => Promise<string>, done: () => void = () => {}): void {
  let busy = false;
  button.addEventListener("click", async () => {
    if (busy) return;
    busy = true;
    button.setAttribute("aria-disabled", "true");
    button.removeAttribute("aria-describedby");
    problem.hidden = true;
    const failure = await action();
    busy = false;
    button.removeAttribute("aria-disabled");
    if (failure !== "") {
      problem.textContent = failure;
      problem.hidden = false;
      button.setAttribute("aria-describedby", problem.id);
      return;
    }
    done();
  });
}

import { stageDone, stepsOf, type DeliveryStage, type DeliveryTarget } from "../deliverymodel.ts";
import { h } from "../dom.ts";

export type DeliveryAct = (label: string, work: () => Promise<unknown>, done: string, names: { id: string; classes?: string; aria?: string }) => HTMLElement;

export function deliverySteps(options: { current: DeliveryStage | null; preferred: DeliveryTarget; act: DeliveryAct; run: (stage: DeliveryStage) => Promise<unknown>; idPrefix: string }): HTMLElement {
  const buttons = stepsOf(options.current, options.preferred).map((step) => {
    const button = options.act(step.label, () => options.run(step.stage), stageDone[step.stage], { id: `${options.idPrefix}-${step.stage}`, classes: step.preferred && !step.reached ? "primary" : "" }) as HTMLButtonElement;
    if (step.reached) button.disabled = true;
    return button;
  });
  return h("div", { class: "delivery-steps", role: "group", "aria-label": "Deliver the work" }, ...buttons);
}

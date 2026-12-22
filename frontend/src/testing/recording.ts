import { TestElement, type Owner } from "./testdom.ts";

export type Call = { name: string; args: unknown[]; transform: number[]; alpha: unknown; fill: unknown; stroke: unknown; smooth: unknown };

export type Recorded = TestElement & {
  calls: Call[];
  props: Record<string, unknown>;
  getContext: (kind: string) => unknown;
};

export function recordingCanvas(owner: Owner): Recorded {
  const calls: Call[] = [];
  const props: Record<string, unknown> = {};
  let transform: number[] = [1, 0, 0, 1, 0, 0];
  const record = (name: string, args: unknown[]) => {
    if (name === "setTransform") transform = args as number[];
    const source = args[0] as { width?: number; height?: number };
    if (name === "drawImage" && (source.width === 0 || source.height === 0)) throw new DOMException("drawImage of a canvas with no size", "InvalidStateError");
    calls.push({ name, args, transform, alpha: props.globalAlpha, fill: props.fillStyle, stroke: props.strokeStyle, smooth: props.imageSmoothingEnabled });
  };
  const gradient = () => ({ addColorStop: (...args: unknown[]) => record("addColorStop", args) });
  const ctx = new Proxy(
    {},
    {
      get: (_target, key: string) => {
        if (key in props) return props[key];
        if (key === "measureText") return (text: string) => (record(key, [text]), { width: [...String(text)].length * 6 });
        if (key === "createLinearGradient" || key === "createRadialGradient") return (...args: unknown[]) => (record(key, args), gradient());
        return (...args: unknown[]) => record(key, args);
      },
      set: (_target, key: string, value) => {
        props[key] = value;
        return true;
      },
    },
  );
  return Object.assign(new TestElement("canvas", owner), { calls, props, getContext: () => ctx });
}

export function recordingFactory(owner: Owner) {
  const made: Recorded[] = [];
  const make = (width: number, height: number): HTMLCanvasElement => {
    const canvas = recordingCanvas(owner);
    canvas.width = width;
    canvas.height = height;
    made.push(canvas);
    return canvas as unknown as HTMLCanvasElement;
  };
  return { make, made };
}

export const asContext = (canvas: Recorded): CanvasRenderingContext2D => canvas.getContext("2d") as CanvasRenderingContext2D;

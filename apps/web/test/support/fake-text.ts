import { vi } from "vitest";

interface Drawn {
  op: "stroke" | "fill";
  text: string;
  at: number[];
  font: string;
  align: string;
  baseline: string;
  style: string;
  lineWidth: number;
  lineJoin: string;
}

// happy-dom には 2D の描画がないので、文字を描くところだけ置き換え、描いたものを記録する。1 文字の幅は 40
export function fakeText(): Drawn[] {
  const drawn: Drawn[] = [];
  const initial = {
    font: "10px sans-serif",
    textAlign: "start",
    textBaseline: "alphabetic",
    lineWidth: 1,
    lineJoin: "miter",
    strokeStyle: "#000000",
    fillStyle: "#000000",
  };
  function contextOf(canvas: HTMLCanvasElement) {
    const state = { ...initial };
    const record =
      (op: Drawn["op"]) =>
      (text: string, ...at: number[]) =>
        drawn.push({
          op,
          text,
          at,
          font: state.font,
          align: state.textAlign,
          baseline: state.textBaseline,
          style: op === "stroke" ? state.strokeStyle : state.fillStyle,
          lineWidth: state.lineWidth,
          lineJoin: state.lineJoin,
        });
    const context = Object.assign(state, {
      measureText: (text: string) => ({
        width: state.font === initial.font ? 1 : text.length * 40 - 0.5,
      }),
      strokeText: record("stroke"),
      fillText: record("fill"),
    });
    // 本物と同じく、大きさを変えると設定が既定に戻る
    for (const side of ["width", "height"]) {
      let size = 0;
      Object.defineProperty(canvas, side, {
        get: () => size,
        set: (v: number) => {
          size = v;
          Object.assign(state, initial);
        },
      });
    }
    return context;
  }
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockImplementation(function getContext(
    this: HTMLCanvasElement,
    kind: string,
  ) {
    return (kind === "2d" ? contextOf(this) : null) as unknown as RenderingContext;
  } as HTMLCanvasElement["getContext"]);
  return drawn;
}

export const texts = (drawn: Drawn[]): string[] =>
  drawn.filter((d) => d.op === "fill").map((d) => d.text);

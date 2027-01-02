import { nextTick } from "vue";

export interface WheelScroll {
  start: () => void;
  place: () => Promise<void>;
  ready: () => Promise<void>;
  finish: () => void;
  close: () => void;
  onTouch: () => void;
  onScroll: () => void;
  pick: (index: number) => void;
  jump: (index: number) => void;
}

// 1 行の高さ（px）。components/NumberWheel.vue の style とそろえる
const rowPx = 44;
// スクロールが止まったとみなす時間
const settleMs = 120;

export function useWheelScroll(wheel: {
  element: () => HTMLElement | null | undefined;
  values: () => readonly number[];
  current: () => number;
  change: (mm: number) => void;
}): WheelScroll {
  let settling: ReturnType<typeof setTimeout> | undefined;
  // opening は開く動きの途中、closed は閉じ始めてから。隠れると scrollTop が 0 に戻るので、ready のときだけスクロールを見る
  let phase: "opening" | "ready" | "closed" = "closed";
  // 画面の側で動かしたスクロールの行き先。値を変えるのは利用者の操作だけにし、どこで止まっても値にしない。
  // スクロールが重なると、ブラウザは行き過ぎて止まることがある。指かホイールで触れたら消す
  let aim: number | undefined;

  function start() {
    phase = "opening";
  }

  // 開ききる前に押されることもあるので、開いたときの値でなく、いまの値に合わせる
  async function place() {
    await nextTick();
    aim = wheel.values().indexOf(wheel.current());
    align(aim);
  }

  function align(index: number) {
    const element = wheel.element();
    const top = index * rowPx;
    // 端数の画素では、入れた値のとおりにならない
    if (element && Math.abs(element.scrollTop - top) >= 1) {
      element.scrollTop = top;
    }
  }

  async function ready() {
    // 開ききる前に触れていれば、スクロールした位置を戻さない
    if (phase === "opening") {
      await place();
      phase = "ready";
    }
  }

  function onTouch() {
    if (phase !== "closed") {
      phase = "ready";
      aim = undefined;
    }
  }

  function settle() {
    clearTimeout(settling);
    settling = undefined;
    if (aim !== undefined) {
      align(aim);
      return;
    }
    const mm = wheel.values()[Math.round((wheel.element()?.scrollTop ?? Number.NaN) / rowPx)];
    if (mm !== undefined && mm !== wheel.current()) {
      wheel.change(mm);
    }
  }

  function onScroll() {
    if (phase === "ready") {
      clearTimeout(settling);
      settling = setTimeout(settle, settleMs);
    }
  }

  function choose(index: number, behavior: ScrollBehavior) {
    const at = Math.min(Math.max(index, 0), wheel.values().length - 1);
    const mm = wheel.values()[at];
    if (mm !== undefined) {
      clearTimeout(settling);
      settling = undefined;
      aim = at;
      wheel.change(mm);
      wheel.element()?.scrollTo({ top: at * rowPx, behavior });
    }
  }

  // 止まりきる前でも、いま真ん中にある値にする
  function finish() {
    if (settling !== undefined) {
      settle();
    }
  }

  function close() {
    finish();
    phase = "closed";
  }

  return {
    start,
    place,
    ready,
    finish,
    close,
    onTouch,
    onScroll,
    pick: (index) => choose(index, phase === "ready" ? "smooth" : "instant"),
    jump: (index) => choose(index, "instant"),
  };
}

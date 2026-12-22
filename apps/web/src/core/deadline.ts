// 期限から lateThresholdMs より遅れたらメインスレッドが塞がっていたとみなし、1 回だけ見直す。
// 届いている Worker の応答とタイマーのどちらが先に処理されるかは決まっていないため
const lateThresholdMs = 50;
const reviewDelayMs = 200;

export interface Deadline {
  cancel: () => void;
}

export function setDeadline(ms: number, onExpire: () => void): Deadline {
  const due = Date.now() + ms;
  let reviewed = false;
  let id: ReturnType<typeof setTimeout>;
  const tick = () => {
    if (!reviewed && Date.now() - due > lateThresholdMs) {
      reviewed = true;
      id = setTimeout(tick, reviewDelayMs);
      return;
    }
    onExpire();
  };
  id = setTimeout(tick, ms);
  return { cancel: () => clearTimeout(id) };
}

import { computed, onScopeDispose, ref, shallowRef } from "vue";
import type { ComputedRef, Ref, ShallowRef } from "vue";

import type { WorkerRequest, WorkerResponse } from "../core/protocol";
import type { GenerateResult, PlateParams } from "../model/plate";

// Worker から何も届かない時間で数え、progress が届くたびに数え直す
const initIdleTimeoutMs = 15_000;
// 約 50 kbit/s でも 5 分で約 1.8 MiB 読める
const initTotalTimeoutMs = 5 * 60_000;
// Worker は onmessage の最初で started を送るので、遅れるのは Worker のイベントループが generate の外で塞がっているとき
const startTimeoutMs = 5000;
// started から数える（Worker の中のタイマーは同期の WASM 呼び出しの間は発火しない）
const generateTimeoutMs = 10_000;
// 期限から lateThresholdMs より遅れたらメインスレッドが塞がっていたとみなし、1 回だけ見直す。
// 届いている Worker の応答とタイマーのどちらが先に処理されるかは決まっていないため
const lateThresholdMs = 50;
const reviewDelayMs = 200;

function setDeadline(ms: number, onExpire: () => void): { cancel: () => void } {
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

// ハッシュ付きの Worker のスクリプトは新しい版の公開で消え、古いページには SPA のフォールバックの index.html が返る
const reloadHint =
  "新しい版を公開したあとは古いページから読めないことがあるので、ページを再読み込みしてください";

interface Request {
  paramsJSON: string;
}

interface Running extends Request {
  id: number;
  timer?: { cancel: () => void };
}

export interface Core {
  version: Ref<string | undefined>;
  result: ShallowRef<GenerateResult | undefined>;
  error: ComputedRef<string | undefined>;
  fatal: Ref<string | undefined>;
  stale: ComputedRef<boolean>;
  busy: Ref<boolean>;
  retryable: ComputedRef<boolean>;
  retrying: Ref<boolean>;
  loadedBytes: Ref<number | undefined>;
  generate: (params: PlateParams) => void;
  retry: () => void;
}

// 送る要求は同時に 1 件、未着手は最新の 1 件だけ持つ。実行中の要求はタイムアウトのときだけ止める
export function useCore(): Core {
  const version = ref<string>();
  const result = shallowRef<GenerateResult>();
  const lastError = ref<string>();
  // retry まで要求を送らない
  const fatal = ref<string>();
  const busy = ref(false);
  const loadedBytes = ref<number>();
  const resultJSON = ref<string>();
  const latestJSON = ref<string>();
  const failedJSON = ref<string>();
  // panic やタイムアウトによる失敗。同じ入力でも次は通りうるので、再試行を出す
  const crashed = ref(false);
  // 再試行を押してから、その結果か失敗が届くまで。別の入力を送るか fatal になったら下ろす
  const retrying = ref(false);
  // fatal のあいだは要求が送られず失敗の文が消えないので、別の入力に変えたら出さない
  const error = computed(() => {
    if (retrying.value || (fatal.value && failedJSON.value !== latestJSON.value)) {
      return;
    }
    return lastError.value;
  });
  const stale = computed(
    () =>
      (Boolean(lastError.value) && failedJSON.value === latestJSON.value) ||
      (Boolean(fatal.value) && resultJSON.value !== latestJSON.value),
  );
  const retryable = computed(
    () =>
      Boolean(fatal.value) ||
      (crashed.value &&
        !busy.value &&
        Boolean(lastError.value) &&
        failedJSON.value === latestJSON.value),
  );

  let worker: Worker | undefined;
  let ready = false;
  let initTimer: { cancel: () => void } | undefined;
  let initTotalTimer: { cancel: () => void } | undefined;
  let running: Running | undefined;
  let pending: Request | undefined;
  // 同じ panic やタイムアウトを繰り返さないよう、作り直しの原因になった入力は送り直さない
  let crashedJSON: string | undefined;
  let lastId = 0;

  function start() {
    ready = false;
    fatal.value = undefined;
    const w = new Worker(new URL("../worker/core.worker.ts", import.meta.url));
    worker = w;
    w.onmessage = (ev: MessageEvent<WorkerResponse>) => {
      if (w !== worker) {
        return;
      }
      try {
        onMessage(ev.data);
      } catch (error_) {
        crash(`Worker からの応答を処理できませんでした: ${String(error_)}`);
      }
    };
    w.onerror = (ev: ErrorEvent) => {
      if (w !== worker) {
        return;
      }
      ev.preventDefault();
      // スクリプトが 404 や MIME 違いのとき、ブラウザは message の無いただの Event を送る
      const msg = (ev.message ?? "").trim() || "Worker の読み込みか実行に失敗しました";
      if (ready) {
        crash(msg);
      } else {
        fail(`コアを起動できませんでした: ${msg.replace(/[。.]$/u, "")}。${reloadHint}`);
      }
    };
    w.onmessageerror = () => {
      if (w === worker) {
        crash("Worker からの応答を受け取れませんでした");
      }
    };
    armInitTimer();
    initTotalTimer = setDeadline(initTotalTimeoutMs, () =>
      fail(`コアの読み込みが ${initTotalTimeoutMs / 60_000} 分で終わらなかったため止めました`),
    );
  }

  function armInitTimer() {
    initTimer?.cancel();
    initTimer = setDeadline(initIdleTimeoutMs, () =>
      fail(`コアの読み込みが ${initIdleTimeoutMs / 1000} 秒進まなかったため止めました`),
    );
  }

  function clearInitTimers() {
    initTimer?.cancel();
    initTotalTimer?.cancel();
  }

  function stop() {
    worker?.terminate();
    worker = undefined;
    ready = false;
    clearInitTimers();
    running?.timer?.cancel();
    running = undefined;
    busy.value = false;
    loadedBytes.value = undefined;
  }

  function fail(message: string) {
    stop();
    retrying.value = false;
    fatal.value = message;
  }

  // 生成していないときに落ちたら、作り直しても同じように落ちて際限なく繰り返しうるので retry を待つ
  function crash(message: string) {
    if (!running) {
      fail(`${message}（生成していないときにコアが止まったため、自動では作り直しません）`);
      return;
    }
    crashedJSON = running.paramsJSON;
    failedJSON.value = running.paramsJSON;
    stop();
    lastError.value = `${message.replace(/[。.]$/u, "")}。入力を変えるか、再試行してください`;
    crashed.value = true;
    retrying.value = false;
    start();
  }

  function onMessage(msg: WorkerResponse) {
    switch (msg.kind) {
      case "progress": {
        if (ready) {
          return;
        }
        loadedBytes.value = msg.loaded;
        armInitTimer();
        return;
      }
      case "ready": {
        clearInitTimers();
        loadedBytes.value = undefined;
        ready = true;
        version.value = msg.version;
        if (pending && pending.paramsJSON === crashedJSON) {
          pending = undefined;
        }
        crashedJSON = undefined;
        sendNext();
        return;
      }
      case "init-error": {
        fail(msg.message);
        return;
      }
      case "started": {
        if (!running || msg.id !== running.id) {
          return;
        }
        running.timer?.cancel();
        running.timer = setDeadline(generateTimeoutMs, () =>
          crash(`生成が ${generateTimeoutMs / 1000} 秒で終わらなかったため止めました`),
        );
        return;
      }
      case "result": {
        const json = running?.paramsJSON;
        if (!finish(msg.id)) {
          return;
        }
        lastError.value = undefined;
        retrying.value = false;
        result.value = msg.result;
        resultJSON.value = json;
        sendNext();
        return;
      }
      case "input-error": {
        const json = running?.paramsJSON;
        if (!finish(msg.id)) {
          return;
        }
        failedJSON.value = json;
        lastError.value = msg.message;
        crashed.value = false;
        retrying.value = false;
        sendNext();
        return;
      }
      case "panic": {
        if (!running || msg.id !== running.id) {
          return;
        }
        // 文が空だと「: 。」だけが残るので、見出しだけにする
        const detail = msg.message.trim();
        const head = "コアの内部でエラーが起きたため作り直しました";
        crash(detail ? `${head}: ${detail}` : head);
        return;
      }
      default: {
        // 型の上では来ないが、Worker との食い違いで来たら、処理できない応答として crash に回す
        // （生成中なら作り直し、生成していなければ fatal にする）
        throw new Error(`知らない応答: ${JSON.stringify(msg satisfies never)}`);
      }
    }
  }

  function finish(id: number): boolean {
    if (!running || id !== running.id) {
      return false;
    }
    running.timer?.cancel();
    running = undefined;
    busy.value = false;
    return true;
  }

  function sendNext() {
    if (!worker || !ready || running || !pending) {
      return;
    }
    const req = pending;
    pending = undefined;
    running = { ...req, id: ++lastId };
    busy.value = true;
    const msg: WorkerRequest = { kind: "generate", id: running.id, paramsJSON: req.paramsJSON };
    worker.postMessage(msg);
    running.timer = setDeadline(startTimeoutMs, () =>
      crash(`コアが ${startTimeoutMs / 1000} 秒たっても生成を始めなかったため作り直しました`),
    );
  }

  function generate(params: PlateParams) {
    const paramsJSON = JSON.stringify(params);
    latestJSON.value = paramsJSON;
    retrying.value = false;
    pending = { paramsJSON };
    sendNext();
  }

  function retry() {
    if (fatal.value) {
      stop();
      start();
      return;
    }
    if (!retryable.value || latestJSON.value === undefined) {
      return;
    }
    crashedJSON = undefined;
    crashed.value = false;
    retrying.value = true;
    pending = { paramsJSON: latestJSON.value };
    sendNext();
  }

  start();
  onScopeDispose(stop);

  return {
    version,
    result,
    error,
    fatal,
    stale,
    busy,
    retryable,
    retrying,
    loadedBytes,
    generate,
    retry,
  };
}

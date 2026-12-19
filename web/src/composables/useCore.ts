import { computed, onScopeDispose, ref, shallowRef } from "vue";
import type { GenerateResult, PlateParams, WorkerRequest, WorkerResponse } from "../core/types";

// Worker が ready か init-error を返すまで待つ時間。WASM の取得が止まったときに検知するため
const initTimeoutMs = 20_000;
// 1 回の生成の上限。Worker が started を送ってから数える（無限ループや極端に遅い入力を止める）
const generateTimeoutMs = 10_000;

interface Request {
  paramsJSON: string;
}

interface Running extends Request {
  id: number;
  timer?: ReturnType<typeof setTimeout>;
}

// コアの Web Worker とのやりとり。
// 同時に送る要求は 1 件だけで、まだ送っていない要求は最新の 1 件だけ持つ（新しい要求で上書きする）。
// 実行中の要求は新しい要求が来ても止めず、タイムアウトのときだけ止める
export function useCore() {
  const version = ref<string>();
  const result = shallowRef<GenerateResult>();
  // 直近の要求の失敗。次に成功したら消す
  const error = ref<string>();
  // Worker を使えない（初期化の失敗）。retry で作り直すまで要求を送らない
  const fatal = ref<string>();
  const busy = ref(false);
  // result を作った入力と、最後に頼まれた入力。fatal のあいだに入力を変えると、表示中の結果は前の入力のものになる
  const resultJSON = ref<string>();
  const latestJSON = ref<string>();
  // 表示中の結果が今の入力のものではない（直近の要求が失敗したか、fatal のあいだに入力が変わった）
  const stale = computed(
    () => Boolean(error.value) || (Boolean(fatal.value) && resultJSON.value !== latestJSON.value),
  );

  let worker: Worker | undefined;
  let ready = false;
  let initTimer: ReturnType<typeof setTimeout> | undefined;
  let running: Running | undefined;
  let pending: Request | undefined;
  // 作り直しの原因になった入力。同じ内容の未着手の要求は送らない（同じ panic やタイムアウトを繰り返す）
  let crashedJSON: string | undefined;
  let lastId = 0;

  function start() {
    ready = false;
    fatal.value = undefined;
    const w = new Worker(new URL("../worker/core.worker.ts", import.meta.url));
    worker = w;
    // 作り直したあとに古い Worker から届いたものは捨てる
    w.onmessage = (ev: MessageEvent<WorkerResponse>) => {
      if (w !== worker) return;
      try {
        onMessage(ev.data);
      } catch (e) {
        crash(`Worker からの応答を処理できませんでした: ${String(e)}`);
      }
    };
    w.onerror = (ev: ErrorEvent) => {
      if (w !== worker) return;
      ev.preventDefault();
      const msg = ev.message || "Worker の読み込みか実行に失敗しました";
      if (ready) crash(msg);
      else fail(`コアを起動できませんでした: ${msg}`);
    };
    w.onmessageerror = () => {
      if (w === worker) crash("Worker からの応答を受け取れませんでした");
    };
    initTimer = setTimeout(() => fail("コアの読み込みが時間内に終わりませんでした"), initTimeoutMs);
  }

  function stop() {
    worker?.terminate();
    worker = undefined;
    ready = false;
    clearTimeout(initTimer);
    if (running) clearTimeout(running.timer);
    running = undefined;
    busy.value = false;
  }

  // 初期化の失敗。作り直しても同じ結果になりうるので自動では作り直さず、retry を待つ
  function fail(message: string) {
    stop();
    fatal.value = message;
  }

  // panic とタイムアウト。Worker を作り直し、落ちた入力は送り直さない。
  // 作り直しは落ちた要求 1 件につき 1 回で、落ちた入力は送り直さないので、ユーザーの入力なしには繰り返さない。
  // 生成していないときに落ちたら（Worker の中の非同期の例外など）、作り直しても同じように落ちて
  // 取得と作り直しを際限なく繰り返しうるので、初期化の失敗と同じく retry を待つ
  function crash(message: string) {
    if (!running) {
      fail(`${message}（生成していないときにコアが止まったため、自動では作り直しません）`);
      return;
    }
    crashedJSON = running.paramsJSON;
    stop();
    error.value = message;
    start();
  }

  function onMessage(msg: WorkerResponse) {
    switch (msg.kind) {
      case "ready":
        clearTimeout(initTimer);
        ready = true;
        version.value = msg.version;
        if (pending && pending.paramsJSON === crashedJSON) pending = undefined;
        crashedJSON = undefined;
        sendNext();
        return;
      case "init-error":
        fail(msg.message);
        return;
      case "started":
        if (!running || msg.id !== running.id) return;
        running.timer = setTimeout(
          () => crash(`生成が ${generateTimeoutMs / 1000} 秒で終わらなかったため止めました`),
          generateTimeoutMs,
        );
        return;
      case "result": {
        const json = running?.paramsJSON;
        if (!finish(msg.id)) return;
        error.value = undefined;
        result.value = msg.result;
        resultJSON.value = json;
        sendNext();
        return;
      }
      case "input-error":
        if (!finish(msg.id)) return;
        error.value = msg.message;
        sendNext();
        return;
      case "panic":
        if (!running || msg.id !== running.id) return;
        crash(`コアの内部でエラーが起きたため作り直しました: ${msg.message}`);
        return;
    }
  }

  function finish(id: number): boolean {
    if (!running || id !== running.id) return false;
    clearTimeout(running.timer);
    running = undefined;
    busy.value = false;
    return true;
  }

  function sendNext() {
    if (!worker || !ready || running || !pending) return;
    const req = pending;
    pending = undefined;
    running = { ...req, id: ++lastId };
    busy.value = true;
    const msg: WorkerRequest = { kind: "generate", id: running.id, paramsJSON: req.paramsJSON };
    worker.postMessage(msg);
  }

  function generate(params: PlateParams) {
    const paramsJSON = JSON.stringify(params);
    latestJSON.value = paramsJSON;
    pending = { paramsJSON };
    sendNext();
  }

  function retry() {
    stop();
    start();
  }

  start();
  onScopeDispose(stop);

  return { version, result, error, fatal, stale, busy, generate, retry };
}

import { computed, onScopeDispose, ref, shallowRef } from "vue";
import type { GenerateResult, PlateParams, WorkerRequest, WorkerResponse } from "../core/types";

// 初期化（wasm_exec.js と core.wasm の取得、WASM の準備）で、Worker から何も届かないまま待つ上限。
// core.wasm は 1 MB ほどあり、遅い回線では取得だけで長くかかるので、全体の時間では切らない。
// Worker は取得の進み（progress）を送り、届くたびに数え直すので、取得が止まったときだけ切れる
const initIdleTimeoutMs = 15_000;
// 要求を送ってから Worker が started を返すまでの上限。
// Worker は onmessage の最初で started を送るので、これが遅れるのは Worker のイベントループが generate の外の処理で
// 塞がっているときで、そのままでは生成のタイマーも張られず止まり続ける。メインスレッドが混んでいる分も見込んで長めにとる
const startTimeoutMs = 5_000;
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
  // 直近の要求の失敗（入力エラー・panic・タイムアウト）。次に成功したら消す
  const lastError = ref<string>();
  // Worker を使えない（初期化の失敗か、生成していないときに Worker が落ちた）。retry で作り直すまで要求を送らない
  const fatal = ref<string>();
  const busy = ref(false);
  // 初期化のあいだに読み込んだ core.wasm のバイト数。読み込みが終われば undefined
  const loadedBytes = ref<number>();
  // result を作った入力、最後に頼まれた入力、lastError を起こした入力
  const resultJSON = ref<string>();
  const latestJSON = ref<string>();
  const failedJSON = ref<string>();
  // 失敗の文。ふだんは次の結果が届くまで出し、届けば消える（入力を変えても、その要求の結果を待つあいだは直前の失敗を示す）。
  // fatal のあいだは要求が送られず、再試行まで消えないので、今の入力が失敗した入力のときだけ出す
  // （入力を変えたあとまで残すと、今の入力の失敗に見える）
  const error = computed(() =>
    fatal.value && failedJSON.value !== latestJSON.value ? undefined : lastError.value,
  );
  // 今の入力の結果を表示できていないとき true。そのあいだ、画面は警告を隠し（今の入力のものに見えるため）、
  // プレビューに前の入力の結果だと示す。次の 2 つのとき:
  //   - 今の入力が失敗した。前に成功した入力がのちに panic やタイムアウトになったときも、今の入力の結果を作り直せなかったので含める
  //     （失敗した入力から変えたなら、その要求は送られて結果を待つところなので含めない）
  //   - fatal のあいだに入力が結果のものから変わった（要求が送られないので、結果は前の入力のまま）
  // 生成していないときにコアが止まっただけなら、表示中の結果は今の入力のものなので含めず、fatal の文だけを出す
  const stale = computed(
    () =>
      (Boolean(lastError.value) && failedJSON.value === latestJSON.value) ||
      (Boolean(fatal.value) && resultJSON.value !== latestJSON.value),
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
    armInitTimer();
  }

  function armInitTimer() {
    clearTimeout(initTimer);
    initTimer = setTimeout(
      () => fail(`コアの読み込みが ${initIdleTimeoutMs / 1000} 秒進まなかったため止めました`),
      initIdleTimeoutMs,
    );
  }

  function stop() {
    worker?.terminate();
    worker = undefined;
    ready = false;
    clearTimeout(initTimer);
    if (running) clearTimeout(running.timer);
    running = undefined;
    busy.value = false;
    loadedBytes.value = undefined;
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
    failedJSON.value = running.paramsJSON;
    stop();
    lastError.value = message;
    start();
  }

  function onMessage(msg: WorkerResponse) {
    switch (msg.kind) {
      case "progress":
        if (ready) return;
        loadedBytes.value = msg.loaded;
        armInitTimer();
        return;
      case "ready":
        clearTimeout(initTimer);
        loadedBytes.value = undefined;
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
        clearTimeout(running.timer);
        running.timer = setTimeout(
          () => crash(`生成が ${generateTimeoutMs / 1000} 秒で終わらなかったため止めました`),
          generateTimeoutMs,
        );
        return;
      case "result": {
        const json = running?.paramsJSON;
        if (!finish(msg.id)) return;
        lastError.value = undefined;
        result.value = msg.result;
        resultJSON.value = json;
        sendNext();
        return;
      }
      case "input-error": {
        const json = running?.paramsJSON;
        if (!finish(msg.id)) return;
        failedJSON.value = json;
        lastError.value = msg.message;
        sendNext();
        return;
      }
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
    // started が届いたら、生成のタイマーに張り替える
    running.timer = setTimeout(
      () => crash(`コアが ${startTimeoutMs / 1000} 秒たっても生成を始めなかったため作り直しました`),
      startTimeoutMs,
    );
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

  return { version, result, error, fatal, stale, busy, loadedBytes, generate, retry };
}

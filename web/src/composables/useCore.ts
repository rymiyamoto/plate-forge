import { computed, onScopeDispose, ref, shallowRef } from "vue";
import type { GenerateResult, PlateParams, WorkerRequest, WorkerResponse } from "../core/types";

// 初期化（wasm_exec.js と core.wasm の取得、WASM の準備）で、Worker から何も届かないまま待つ上限。
// Worker は取得の進み（progress）を送り、届くたびに数え直すので、取得が止まったときに切れる
const initIdleTimeoutMs = 15_000;
// 初期化の全体の上限。core.wasm は約 1.2 MB で、2G 相当の回線（約 50 kbit/s、6 KB/s ほど）でも 3〜4 分で読み終わる。
// それより遅い応答（少しずつ進み続けるもの）は使えないものとみなして止め、再試行を出す
const initTotalTimeoutMs = 5 * 60_000;
// 要求を送ってから Worker が started を返すまでの上限。
// Worker は onmessage の最初で started を送るので、これが遅れるのは Worker のイベントループが generate の外の処理で
// 塞がっているときで、そのままでは生成のタイマーも張られず止まり続ける。メインスレッドが塞がった分は setDeadline が見直す
const startTimeoutMs = 5_000;
// 1 回の生成の上限。Worker が started を送ってから数える（無限ループや極端に遅い入力を止める）
const generateTimeoutMs = 10_000;
// タイマーが期限からこれ以上遅れて呼ばれたら、メインスレッドが塞がっていたとみなす（ms）。
// そのあいだに Worker の応答（started や result）が届いていても、どちらが先に処理されるかは決まっていない
// （Chrome で一定しない）ので、すぐには切らず、この時間だけ待って届いた応答を先に処理させてから見直す
const lateToleranceMs = 1_000;

// 期限が来たら onExpire を呼ぶ。メインスレッドが塞がって遅れたときは、上のとおり見直しを挟む
function setDeadline(ms: number, onExpire: () => void): { cancel(): void } {
  let due = Date.now() + ms;
  let id: ReturnType<typeof setTimeout>;
  const tick = () => {
    if (Date.now() - due > lateToleranceMs) {
      due = Date.now() + lateToleranceMs;
      id = setTimeout(tick, lateToleranceMs);
      return;
    }
    onExpire();
  };
  id = setTimeout(tick, ms);
  return { cancel: () => clearTimeout(id) };
}

// Worker のスクリプト（ハッシュ付きの名前）は、新しい版を公開すると消える。古いページが読もうとすると
// SPA のフォールバックで index.html が返り、構文エラーになる。再試行しても同じ URL なので、再読み込みを勧める
const reloadHint = "新しい版を公開したあとは古いページから読めないことがあるので、ページを再読み込みしてください";

interface Request {
  paramsJSON: string;
}

interface Running extends Request {
  id: number;
  timer?: { cancel(): void };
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
  let initTimer: { cancel(): void } | undefined;
  let initTotalTimer: { cancel(): void } | undefined;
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
      else fail(`コアを起動できませんでした: ${msg}。${reloadHint}`);
    };
    w.onmessageerror = () => {
      if (w === worker) crash("Worker からの応答を受け取れませんでした");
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
        clearInitTimers();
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
        running.timer?.cancel();
        running.timer = setDeadline(generateTimeoutMs, () =>
          crash(`生成が ${generateTimeoutMs / 1000} 秒で終わらなかったため止めました`),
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
    running.timer?.cancel();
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
    running.timer = setDeadline(startTimeoutMs, () =>
      crash(`コアが ${startTimeoutMs / 1000} 秒たっても生成を始めなかったため作り直しました`),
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

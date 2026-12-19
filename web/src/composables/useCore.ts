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
  // 直近の要求の失敗（入力エラー・panic・タイムアウト）。次に成功したら消す
  const lastError = ref<string>();
  // Worker を使えない（初期化の失敗）。retry で作り直すまで要求を送らない
  const fatal = ref<string>();
  const busy = ref(false);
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
    failedJSON.value = running.paramsJSON;
    stop();
    lastError.value = message;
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

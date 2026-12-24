import type { ExportFormat, GenerateResult } from "../model/plate";
import { setDeadline } from "./deadline";
import type { Deadline } from "./deadline";
import type { CoreInput, WorkerRequest, WorkerResponse } from "./protocol";

// Worker から何も届かない時間で数え、progress が届くたびに数え直す
const initIdleTimeoutMs = 15_000;
// 約 50 kbit/s でも 5 分で約 1.8 MiB 読める
const initTotalTimeoutMs = 5 * 60_000;
// Worker は onmessage の最初で started を送るので、遅れるのは Worker のイベントループがコアの呼び出しの外で塞がっているとき
const startTimeoutMs = 5000;
// started から数える（Worker の中のタイマーは同期の WASM 呼び出しの間は発火しない）
const generateTimeoutMs = 10_000;
// 書き出しは、生成し直したうえに頂点の並べ替えと XML の組み立てがある。Node で測ると、生成が 9.95 秒の SVG で 3MF は 11.7〜14.5 秒
const exportTimeoutMs = 20_000;
// TinyGo の GC は数 MiB の確保を回収し損ねることがあり、WASM のメモリは縮まないので、超えたら Worker ごと捨てる。
// メモリは倍々に増えるので、作り直すのは 1 GiB になったとき。TinyGo 0.42.0 で測ると、点が 20,000 個の SVG は 200 回でも
// 512 MiB に収まって作り直さず、59,000 個だと 5 回目で 1 GiB になり、放っておくと 78 回目に 4 GiB で落ちた
const maxMemoryBytes = 512 * 1024 * 1024;
// ハッシュ付きの Worker のスクリプトは新しい版の公開で消え、古いページには SPA のフォールバックの index.html が返る
const reloadHint =
  "新しい版を公開したあとは古いページから読めないことがあるので、ページを再読み込みしてください";
const crashHint = "入力を変えるか、再試行してください";
const stoppedMessage = "コアが止まっているため、書き出せませんでした";
const exportHint = "もう一度ダウンロードするか、入力を変えてください";
// 土台と文字だけなら、上限の 200 文字でも 0.5 秒ほどで終わるので、ロゴがあるときの時間切れはロゴのせいとみてよい
const slowLogoHint =
  "ロゴが複雑すぎるかもしれません。形を減らすか単純にして選び直すか、ロゴを外してください";

export interface ExportJob {
  input: CoreInput;
  format: ExportFormat;
  fileName: string;
}

interface Running {
  id: number;
  input: CoreInput;
  // 生成でなく、このファイルの書き出し
  file?: ExportJob;
  timer?: Deadline;
}

// ロゴは 10 MiB を超えうるので中身を比べない。選ぶたびに新しい配列になる。フォントは、同じものなら同じ配列で渡す
export function sameInput(a: CoreInput | undefined, b: CoreInput | undefined): boolean {
  return a?.paramsJSON === b?.paramsJSON && a?.logo === b?.logo && a?.font === b?.font;
}

function workName({ file }: Running): string {
  return file ? "書き出し" : "生成";
}

export interface CoreEvents {
  starting: () => void;
  // core.wasm の読み込んだバイト数
  progress: (loaded: number) => void;
  ready: (version: string) => void;
  sent: () => void;
  // メモリを空けるための作り直しか書き出しのあいだ、生成の要求を待たせている。作り直しは知らせないので、生成中として見せる
  waiting: () => void;
  // 待たせていた生成を、落ちる原因になった入力と同じなので送らずに捨てた
  dropped: () => void;
  result: (input: CoreInput, result: GenerateResult) => void;
  inputError: (input: CoreInput, message: string) => void;
  exported: (job: ExportJob, data: Uint8Array<ArrayBuffer>) => void;
  // 書き出しが終わらずに止まったときも、始められなかったときも知らせる
  exportFailed: (message: string) => void;
  // 生成中に止まった。このあと自動で作り直す
  crashed: (input: CoreInput, message: string) => void;
  // 止めてある。自動では作り直さず、start を待つ
  fatal: (message: string) => void;
  stopped: () => void;
}

export interface CoreClient {
  start: () => void;
  stop: () => void;
  send: (input: CoreInput) => void;
  // 落ちる原因になった入力でも送り直す
  resend: (input: CoreInput) => void;
  // 前の書き出しの exported か exportFailed が届いてから呼ぶ
  exportFile: (job: ExportJob) => void;
}

// 送る要求は同時に 1 件、未着手は生成の最新の 1 件と書き出しの 1 件だけ持つ。実行中の要求はタイムアウトのときだけ止める
export function createCoreClient(events: CoreEvents): CoreClient {
  let worker: Worker | undefined;
  let ready = false;
  // いまの Worker は、メモリを空けるためか書き出しの失敗で、生成の失敗とは関係なく作り直したもの
  let recycled = false;
  let initTimer: Deadline | undefined;
  let initTotalTimer: Deadline | undefined;
  let running: Running | undefined;
  let pending: CoreInput | undefined;
  // 頼まれてから終わるまでの書き出し。生成に上書きされないよう pending と分ける
  let exportJob: ExportJob | undefined;
  // 同じ panic やタイムアウトを繰り返さないよう、作り直しの原因になった入力は送り直さない
  let crashedInput: CoreInput | undefined;
  // いまの Worker のコアが持っているフォント。数 MB あるので、違うときだけ送る
  let coreFont: Uint8Array | undefined;
  let lastId = 0;

  function start() {
    ready = false;
    events.starting();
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
    recycled = false;
    coreFont = undefined;
    clearInitTimers();
    running?.timer?.cancel();
    running = undefined;
    events.stopped();
  }

  function fail(message: string) {
    stop();
    events.fatal(message);
    if (exportJob) {
      failExport(stoppedMessage);
    }
  }

  function failExport(message: string) {
    exportJob = undefined;
    events.exportFailed(message);
  }

  function recycle() {
    stop();
    start();
    recycled = true;
    if (pending) {
      events.waiting();
    }
  }

  // 要求を終えたあとに呼ぶ
  function proceed(memoryBytes: number) {
    if (memoryBytes <= maxMemoryBytes) {
      sendNext();
    } else {
      recycle();
    }
  }

  // 生成も書き出しもしていないときに落ちたら、作り直しても同じように落ちて際限なく繰り返しうるので retry を待つ
  function crash(message: string, hint?: string) {
    if (!running) {
      fail(`${message}（生成していないときにコアが止まったため、自動では作り直しません）`);
      return;
    }
    const { input, file } = running;
    const text = `${message.replace(/[。.]$/u, "")}。`;
    if (file) {
      // プレビューの結果は正しいままなので、生成の失敗にはしない
      recycle();
      failExport(text + (hint ?? exportHint));
      return;
    }
    crashedInput = input;
    stop();
    events.crashed(input, text + (hint ?? crashHint));
    start();
  }

  function onMessage(msg: WorkerResponse) {
    switch (msg.kind) {
      case "progress": {
        if (ready) {
          return;
        }
        events.progress(msg.loaded);
        armInitTimer();
        return;
      }
      case "ready": {
        clearInitTimers();
        ready = true;
        events.ready(msg.version);
        if (pending && sameInput(pending, crashedInput)) {
          pending = undefined;
          events.dropped();
        }
        crashedInput = undefined;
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
        const hint = running.input.logo ? slowLogoHint : undefined;
        const work = workName(running);
        const limitMs = running.file ? exportTimeoutMs : generateTimeoutMs;
        running.timer?.cancel();
        running.timer = setDeadline(limitMs, () =>
          crash(`${work}が ${limitMs / 1000} 秒で終わらなかったため止めました`, hint),
        );
        return;
      }
      case "font-set": {
        if (running && msg.id === running.id) {
          coreFont = running.input.font;
        }
        return;
      }
      case "result": {
        const done = running?.file ? undefined : finish(msg.id);
        if (!done) {
          return;
        }
        events.result(done.input, msg.result);
        proceed(msg.memoryBytes);
        return;
      }
      case "exported": {
        const file = running?.file && finish(msg.id)?.file;
        if (!file) {
          return;
        }
        exportJob = undefined;
        events.exported(file, msg.data);
        proceed(msg.memoryBytes);
        return;
      }
      case "input-error": {
        const done = finish(msg.id);
        if (!done) {
          return;
        }
        if (done.file) {
          failExport(msg.message);
        } else {
          events.inputError(done.input, msg.message);
        }
        proceed(msg.memoryBytes);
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

  // 終えた要求を返す。実行中のものでなければ undefined
  function finish(id: number): Running | undefined {
    if (!running || id !== running.id) {
      return undefined;
    }
    const done = running;
    done.timer?.cancel();
    running = undefined;
    return done;
  }

  function payload(input: CoreInput): CoreInput {
    const { font, ...rest } = input;
    return font === coreFont ? rest : input;
  }

  function sendNext() {
    if (!worker || !ready || running) {
      return;
    }
    const id = ++lastId;
    let msg: WorkerRequest;
    // 押したときのプレビューのファイルなので、後から来た生成より先に送る
    if (exportJob) {
      const { input, format } = exportJob;
      running = { id, input, file: exportJob };
      msg = { kind: "export", id, format, ...payload(input) };
    } else if (pending) {
      running = { id, input: pending };
      msg = { kind: "generate", id, ...payload(pending) };
      pending = undefined;
      events.sent();
    } else {
      return;
    }
    // 寸法だけの変更や再試行、Worker の作り直しでまた送るので、ロゴとフォントは転送（transfer）せずに写しを渡す
    try {
      worker.postMessage(msg);
    } catch (error_) {
      // 大きいロゴやフォントの写しを確保できないなど
      crash(`コアに入力を渡せませんでした: ${String(error_)}`);
      return;
    }
    const work = workName(running);
    running.timer = setDeadline(startTimeoutMs, () =>
      crash(`コアが ${startTimeoutMs / 1000} 秒たっても${work}を始めなかったため作り直しました`),
    );
  }

  function send(input: CoreInput) {
    pending = input;
    if (recycled || exportJob) {
      events.waiting();
    }
    sendNext();
  }

  function resend(input: CoreInput) {
    crashedInput = undefined;
    send(input);
  }

  function exportFile(job: ExportJob) {
    exportJob = job;
    if (worker) {
      sendNext();
    } else {
      failExport(stoppedMessage);
    }
  }

  return { start, stop, send, resend, exportFile };
}

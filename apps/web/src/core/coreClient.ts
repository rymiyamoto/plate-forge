import { logFailure } from "../model/logFailure";
import type { Message } from "../model/message";
import type { ExportFormat, GenerateResult } from "../model/plate";
import { coreErrorMessage } from "./coreErrorMessage";
import { setDeadline } from "./deadline";
import type { Deadline } from "./deadline";
import type { CoreInput, RequestResponse, WorkerRequest } from "./protocol";
import { startWorkerSession } from "./workerSession";
import type { WorkerSession } from "./workerSession";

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
const crashHints = ["入力内容を変更するか、再試行してください"];
const stoppedMessage: Message = {
  title: "ファイルを書き出せませんでした",
  details: ["再試行してから、もう一度保存してください"],
};
// 止まる前に出した生成の失敗と並んで出るので、見出しを分ける
const haltedMessage: Message = {
  title: "処理が停止しました",
  details: ["再試行するか、ページを再読み込みしてください"],
};
const exportHints = ["もう一度保存するか、入力内容を変更してください"];
// 土台と文字だけなら、上限の 200 文字でも 0.5 秒ほどで終わるので、ロゴがあるときの時間切れはロゴのせいとみてよい
const slowLogoHints = [
  "ロゴが複雑すぎる可能性があります",
  "単純な形のロゴに変更するか、画像を削除してください",
];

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
  inputError: (input: CoreInput, message: Message) => void;
  exported: (job: ExportJob, data: Uint8Array<ArrayBuffer>) => void;
  // 書き出しが終わらずに止まったときも、始められなかったときも知らせる
  exportFailed: (message: Message) => void;
  // 生成中に止まった。このあと自動で作り直す
  crashed: (input: CoreInput, message: Message) => void;
  // 止めてある。自動では作り直さず、start を待つ
  fatal: (message: Message) => void;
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
  let session: WorkerSession | undefined;
  // いまの Worker は、メモリを空けるためか書き出しの失敗で、生成の失敗とは関係なく作り直したもの
  let recycled = false;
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
    events.starting();
    session = startWorkerSession({
      progress: events.progress,
      ready: onReady,
      response: onResponse,
      startFailed: fail,
      crashed: breakDown,
    });
  }

  function stop() {
    session?.close();
    session = undefined;
    recycled = false;
    coreFont = undefined;
    running?.timer?.cancel();
    running = undefined;
    events.stopped();
  }

  function fail(message: Message) {
    stop();
    events.fatal(message);
    if (exportJob) {
      failExport(stoppedMessage);
    }
  }

  function failExport(message: Message) {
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

  // 使う人には直せない内部の失敗
  function breakDown(cause: unknown) {
    logFailure("コアが止まりました", cause);
    crash(running?.file ? "ファイルを書き出せませんでした" : "うまく処理できませんでした");
  }

  // 生成も書き出しもしていないときに落ちたら、作り直しても同じように落ちて際限なく繰り返しうるので retry を待つ
  function crash(title: string, hints?: string[]) {
    if (!running) {
      fail(haltedMessage);
      return;
    }
    const { input, file } = running;
    if (file) {
      // プレビューの結果は正しいままなので、生成の失敗にはしない
      recycle();
      failExport({ title, details: hints ?? exportHints });
      return;
    }
    crashedInput = input;
    stop();
    events.crashed(input, { title, details: hints ?? crashHints });
    start();
  }

  function onReady(version: string) {
    events.ready(version);
    if (pending && sameInput(pending, crashedInput)) {
      pending = undefined;
      events.dropped();
    }
    crashedInput = undefined;
    sendNext();
  }

  function onResponse(msg: RequestResponse) {
    switch (msg.kind) {
      case "started": {
        if (!running || msg.id !== running.id) {
          return;
        }
        const hints = running.input.logo ? slowLogoHints : undefined;
        const work = workName(running);
        const limitMs = running.file ? exportTimeoutMs : generateTimeoutMs;
        running.timer?.cancel();
        running.timer = setDeadline(limitMs, () =>
          crash(`${work}が ${limitMs / 1000} 秒以内に終わらなかったため、停止しました`, hints),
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
        const message = coreErrorMessage(msg.message);
        if (done.file) {
          failExport(message);
        } else {
          events.inputError(done.input, message);
        }
        proceed(msg.memoryBytes);
        return;
      }
      case "panic": {
        if (running && msg.id === running.id) {
          breakDown(msg.message);
        }
        return;
      }
      default: {
        // 型の上では来ないが、Worker との食い違いで来たら、処理できない応答として crash に回す
        // （生成中なら作り直し、生成していなければ fatal にする）
        const { kind }: { kind: unknown } = msg satisfies never;
        throw new Error(`知らない応答: ${String(kind)}`);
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
    if (!session?.ready || running) {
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
    // 寸法だけの変更や再試行、Worker の作り直しでまた送るので、ロゴとフォントは転送（transfer）せずにコピーを渡す
    try {
      session.post(msg);
    } catch (error_) {
      // 大きいロゴやフォントのコピーを確保できないなど
      breakDown(error_);
      return;
    }
    const work = workName(running);
    running.timer = setDeadline(startTimeoutMs, () =>
      crash(`${work}が ${startTimeoutMs / 1000} 秒たっても始まらなかったため、停止しました`),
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
    if (session) {
      sendNext();
    } else {
      failExport(stoppedMessage);
    }
  }

  return { start, stop, send, resend, exportFile };
}

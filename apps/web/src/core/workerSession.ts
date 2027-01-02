import { logFailure } from "../model/logFailure";
import type { Message } from "../model/message";
import { setDeadline } from "./deadline";
import type { Deadline } from "./deadline";
import type { RequestResponse, WorkerRequest, WorkerResponse } from "./protocol";

// Worker から何も届かない時間で数え、progress が届くたびに数え直す
const initIdleTimeoutMs = 15_000;
// 約 50 kbit/s でも 5 分で約 1.8 MiB 読める
const initTotalTimeoutMs = 5 * 60_000;
// 再読み込みも勧めるのは、ハッシュ付きの Worker のスクリプトが新しいバージョンの公開で消え、
// 古いページには SPA のフォールバックの index.html が返り続けるため
const startFailure: Message = {
  title: "準備に失敗しました",
  details: ["しばらく待ってから再試行するか、ページを再読み込みしてください"],
};
const slowStartHints = ["通信を確認して再試行してください"];

export interface WorkerSessionEvents {
  progress: (loadedBytes: number) => void;
  ready: (version: string) => void;
  response: (msg: RequestResponse) => void;
  startFailed: (message: Message) => void;
  crashed: (cause: unknown) => void;
}

export interface WorkerSession {
  readonly ready: boolean;
  post: (msg: WorkerRequest) => void;
  close: () => void;
}

// startFailed や crashed を呼んでも自分では閉じない。作り直すかは呼ぶ側が決める
export function startWorkerSession(events: WorkerSessionEvents): WorkerSession {
  const worker = new Worker(new URL("../worker/core.worker.ts", import.meta.url));
  let ready = false;
  let closed = false;
  let idleTimer: Deadline | undefined;

  worker.onmessage = (ev: MessageEvent<WorkerResponse>) => {
    if (closed) {
      return;
    }
    try {
      onMessage(ev.data);
    } catch (error_) {
      events.crashed(error_);
    }
  };
  worker.onerror = (ev: ErrorEvent) => {
    if (closed) {
      return;
    }
    ev.preventDefault();
    // スクリプトが 404 や MIME 違いのとき、ブラウザは message の無いただの Event を送る
    const msg = (ev.message ?? "").trim() || "Worker の読み込みか実行に失敗しました";
    if (ready) {
      events.crashed(msg);
    } else {
      failStart(msg);
    }
  };
  worker.onmessageerror = () => {
    if (!closed) {
      events.crashed("Worker からの応答を受け取れませんでした");
    }
  };
  armIdleTimer();
  const totalTimer = setDeadline(initTotalTimeoutMs, () =>
    events.startFailed({
      title: `準備が ${initTotalTimeoutMs / 60_000} 分以内に終わらなかったため、停止しました`,
      details: slowStartHints,
    }),
  );

  function failStart(cause: string) {
    logFailure("コアの読み込みに失敗しました", cause);
    events.startFailed(startFailure);
  }

  function armIdleTimer() {
    idleTimer?.cancel();
    idleTimer = setDeadline(initIdleTimeoutMs, () =>
      events.startFailed({
        title: `準備が ${initIdleTimeoutMs / 1000} 秒間進まなかったため、停止しました`,
        details: slowStartHints,
      }),
    );
  }

  function clearTimers() {
    idleTimer?.cancel();
    totalTimer.cancel();
  }

  function onMessage(msg: WorkerResponse) {
    switch (msg.kind) {
      case "progress": {
        if (ready) {
          return;
        }
        // 知らせた先で閉じられることがあるので、期限は先に張り直す
        armIdleTimer();
        events.progress(msg.loaded);
        return;
      }
      case "ready": {
        clearTimers();
        ready = true;
        events.ready(msg.version);
        return;
      }
      case "init-error": {
        failStart(msg.message);
        return;
      }
      default: {
        events.response(msg);
      }
    }
  }

  return {
    get ready() {
      return ready;
    },
    post: (msg) => worker.postMessage(msg),
    close() {
      closed = true;
      worker.terminate();
      clearTimers();
    },
  };
}

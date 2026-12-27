import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { createCoreClient } from "../../src/core/coreClient";
import type { CoreClient, CoreEvents } from "../../src/core/coreClient";
import type { WorkerResponse } from "../../src/core/protocol";

const noop = () => {};

class FakeWorker {
  static instances: FakeWorker[] = [];
  onmessage?: (ev: { data: WorkerResponse }) => void;
  terminated = false;
  constructor() {
    FakeWorker.instances.push(this);
  }
  terminate() {
    this.terminated = true;
  }
}

beforeEach(() => {
  FakeWorker.instances = [];
  vi.stubGlobal("Worker", FakeWorker);
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

test("progress の中で止めて起動し直しても、前の Worker の期限で新しい Worker を止めない", () => {
  const fatal = vi.fn<CoreEvents["fatal"]>();
  const client: CoreClient = createCoreClient({
    starting: noop,
    progress() {
      client.stop();
      client.start();
    },
    ready: noop,
    sent: noop,
    waiting: noop,
    dropped: noop,
    result: noop,
    inputError: noop,
    exported: noop,
    exportFailed: noop,
    crashed: noop,
    fatal,
    stopped: noop,
  });
  client.start();
  FakeWorker.instances[0]?.onmessage?.({ data: { kind: "progress", loaded: 1 } });
  FakeWorker.instances[1]?.onmessage?.({ data: { kind: "ready", version: "v" } });
  vi.advanceTimersByTime(5 * 60_000);
  expect(fatal).not.toHaveBeenCalled();
  expect(FakeWorker.instances.map((w) => w.terminated)).toStrictEqual([true, false]);
});

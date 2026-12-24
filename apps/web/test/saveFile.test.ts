// @vitest-environment happy-dom

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { exportFileName, saveFile } from "../src/composables/saveFile";

describe(exportFileName, () => {
  it.each([
    { logo: undefined, format: "stl", want: "plate.stl" },
    { logo: "ring.svg", format: "stl", want: "ring.stl" },
    { logo: "ring.svg", format: "3mf", want: "ring.3mf" },
    { logo: "ring.png", format: "stl", want: "ring.stl" },
    { logo: "ring.JPEG", format: "3mf", want: "ring.3mf" },
    { logo: "ring.v2.svg", format: "stl", want: "ring.v2.stl" },
    { logo: "ring", format: "stl", want: "ring.stl" },
    { logo: "会社 ロゴ.SVG", format: "stl", want: "会社 ロゴ.stl" },
    { logo: "ring.", format: "stl", want: "ring.stl" },
    { logo: ".svg", format: "stl", want: "plate.stl" },
    { logo: "", format: "3mf", want: "plate.3mf" },
    { logo: undefined, format: "stand", want: "stand.stl" },
    { logo: "ring.svg", format: "stand", want: "stand.stl" },
  ] as const)("$logo を $format にすると $want", ({ logo, format, want }) => {
    expect(exportFileName(logo, format)).toBe(want);
  });
});

describe(saveFile, () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("バイト列を名前を付けてダウンロードし、1 分後に URL を解放する", async () => {
    const create = vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:x");
    const revoke = vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => {});
    const clicked: { href: string; download: string }[] = [];
    vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function click(
      this: HTMLAnchorElement,
    ) {
      clicked.push({ href: this.href, download: this.download });
    });

    saveFile("ring.stl", new Uint8Array([1, 2, 3]));
    expect(clicked).toStrictEqual([{ href: "blob:x", download: "ring.stl" }]);
    const blob = create.mock.lastCall?.[0] as Blob;
    expect(blob.type).toBe("application/octet-stream");
    expect(new Uint8Array(await blob.arrayBuffer())).toStrictEqual(new Uint8Array([1, 2, 3]));

    vi.advanceTimersByTime(59_999);
    expect(revoke).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(revoke.mock.calls).toStrictEqual([["blob:x"]]);
  });
});

// @vitest-environment happy-dom

import { beforeEach, describe, expect, it } from "vitest";

import { readSceneColors } from "../src/preview/sceneColors";
import { applyStyle } from "./scene-style.ts";

beforeEach(applyStyle);

describe(readSceneColors, () => {
  it.each([
    { key: "background", want: "#e9edf2" },
    { key: "bedAxis", want: "#8c959f" },
    { key: "bedGrid", want: "#c8d1da" },
    { key: "dimensionLine", want: "#57606a" },
    { key: "dimensionInk", want: "#1f2328" },
    { key: "dimensionHalo", want: "#fff" },
  ] as const)("$key は $want", ({ key, want }) => {
    expect(readSceneColors()[key]).toBe(want);
  });
});

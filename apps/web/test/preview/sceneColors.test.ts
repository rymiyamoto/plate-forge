// @vitest-environment happy-dom

import { describe, expect, it } from "vitest";

import { readSceneColors } from "../../src/preview/sceneColors";
import { applyStyle } from "../support/scene-style.ts";

describe(readSceneColors, () => {
  it.each([
    { key: "background", light: "#e9edf2", dark: "#0f1318" },
    { key: "bedAxis", light: "#8c959f", dark: "#5a6673" },
    { key: "bedGrid", light: "#c8d1da", dark: "#2c353f" },
    { key: "dimensionLine", light: "#57606a", dark: "#9aa7b5" },
    { key: "dimensionInk", light: "#1f2328", dark: "#f0f4f8" },
    { key: "dimensionHalo", light: "#fff", dark: "#0f1318" },
    { key: "baseEdge", light: undefined, dark: "#93a1b0" },
  ] as const)("$key は、明るい方が $light、暗い方が $dark", ({ key, light, dark }) => {
    applyStyle("light");
    expect(readSceneColors()[key]).toBe(light);
    applyStyle("dark");
    expect(readSceneColors()[key]).toBe(dark);
  });
});

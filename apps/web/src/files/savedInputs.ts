import { defaultFont, fonts } from "../model/font";
import type { FontId } from "../model/font";
import { defaultParams, logoAreas } from "../model/plate";
import type { PlateParams } from "../model/plate";
import { colorChoices, defaultColors } from "../model/plateColor";
import type { PlateColors } from "../model/plateColor";
import { rangeOf } from "../model/plateRange";
import type { NumberKey } from "../model/plateRange";

export interface Inputs {
  params: PlateParams;
  ams: boolean;
  // サイズを自分で選んだ
  sizeChosen: boolean;
  fontId: FontId;
  colors: PlateColors;
}

// large は大きくて残せなかった、halted は処理の途中でタブごと止まったとみて外した
export type LostReason = "large" | "halted";
export type SavedLogo = { name: string } & ({ bytes: Uint8Array } | { lost: LostReason });

const inputsKey = "inputs";
// 数 MB になるので、入力のたびに書かないよう分ける
const logoKey = "logo";
// 生成を始めたまま、終わりが届かなかった回数
const unfinishedKey = "unfinished";
// 生成のあいだに再読み込みしただけでも 1 回は残る
const maxUnfinished = 1;

// 無ければ空
function read(key: string): string {
  try {
    return sessionStorage.getItem(key) ?? "";
  } catch {
    return "";
  }
}

function write(key: string, value: string): boolean {
  try {
    sessionStorage.setItem(key, value);
    return true;
  } catch {
    return false;
  }
}

function remove(key: string) {
  try {
    sessionStorage.removeItem(key);
  } catch {
    // 使えないブラウザでは、残っているものも無い
  }
}

// 1 バイトを 1 文字にする。ブラウザの上限（約 5 MiB）まで使え、base64 では 3/4 に減る
function toText(bytes: Uint8Array): string {
  // 1 回の呼び出しに渡せる引数の数には上限がある
  const chunk = 0x80_00;
  let text = "";
  for (let i = 0; i < bytes.length; i += chunk) {
    text += String.fromCodePoint(...bytes.subarray(i, i + chunk));
  }
  return text;
}

function toBytes(text: string): Uint8Array {
  const bytes = new Uint8Array(text.length);
  for (let i = 0; i < bytes.length; i++) {
    bytes[i] = Number(text.codePointAt(i));
  }
  return bytes;
}

function fields(value: unknown): Record<string, unknown> {
  return typeof value === "object" && value !== null ? { ...value } : {};
}

function parse(json: string): Record<string, unknown> {
  try {
    return fields(JSON.parse(json));
  } catch {
    return {};
  }
}

const oneOf = <T>(list: readonly T[], value: unknown, fallback: T): T =>
  list.find((item) => item === value) ?? fallback;

function numberOf(params: Record<string, unknown>, key: NumberKey): number {
  const value = params[key];
  // 縦を決めたあとでタブを付けると上限を超えるが、画面はその値を残すので、タブなしの範囲で見る
  const { min, max, digits } = rangeOf(key, false);
  const ok =
    typeof value === "number" &&
    value >= min &&
    value <= max &&
    Number(value.toFixed(digits)) === value;
  return ok ? value : defaultParams[key];
}

function unfinished(): number {
  const text = read(unfinishedKey);
  return /^\d+$/u.test(text) ? Number(text) : 0;
}

// コアに生成を頼む直前に呼ぶ。増やす前の回数を返す
export function beginGeneration(): number {
  const before = unfinished();
  write(unfinishedKey, String(before + 1));
  return before;
}

export function endGeneration(left: number): void {
  if (left > 0) {
    write(unfinishedKey, String(left));
  } else {
    remove(unfinishedKey);
  }
}

function loadLogo(saved: Record<string, unknown>): SavedLogo | undefined {
  const { logoName: name } = saved;
  if (typeof name !== "string") {
    return undefined;
  }
  const text = read(logoKey);
  if (text === "") {
    return { name, lost: "large" };
  }
  if (unfinished() <= maxUnfinished) {
    return { name, bytes: toBytes(text) };
  }
  // タブごと落ちる画像だと、戻すたびに落ちて抜けられない
  remove(logoKey);
  write(inputsKey, JSON.stringify({ ...saved, logoName: undefined }));
  endGeneration(0);
  return { name, lost: "halted" };
}

// 書き換えられたものや前のバージョンのものもありうるので、項目ごとに確かめ、使えないものだけを既定値にする
export function loadInputs(): Inputs & { logo: SavedLogo | undefined } {
  const saved = parse(read(inputsKey));
  const params = fields(saved["params"]);
  const colors = fields(saved["colors"]);
  const hexes = colorChoices.map(({ hex }) => hex as string);
  const { text } = params;
  return {
    params: {
      widthMm: numberOf(params, "widthMm"),
      heightMm: numberOf(params, "heightMm"),
      baseMm: numberOf(params, "baseMm"),
      raiseMm: numberOf(params, "raiseMm"),
      layerMm: numberOf(params, "layerMm"),
      firstLayerMm: numberOf(params, "firstLayerMm"),
      tab: params["tab"] === true,
      text: typeof text === "string" ? text : defaultParams.text,
      textMm: numberOf(params, "textMm"),
      logoArea: oneOf(logoAreas, params["logoArea"], defaultParams.logoArea),
    },
    ams: saved["ams"] === true,
    sizeChosen: saved["sizeChosen"] === true,
    fontId: oneOf(Object.keys(fonts) as FontId[], saved["fontId"], defaultFont),
    colors: {
      base: oneOf(hexes, colors["base"], defaultColors.base),
      raised: oneOf(hexes, colors["raised"], defaultColors.raised),
    },
    logo: loadLogo(saved),
  };
}

export function saveLogo(bytes: Uint8Array | undefined): void {
  // 書けなかったときに前の画像が残ると、次に違う画像が戻る
  remove(logoKey);
  if (bytes) {
    write(logoKey, toText(bytes));
  }
}

export function saveInputs(inputs: Inputs, logoName: string | undefined): void {
  const json = JSON.stringify({ ...inputs, logoName });
  if (!write(inputsKey, json)) {
    // 画像が上限の近くまで使っていると、文字を足しただけで入らなくなる
    remove(logoKey);
    write(inputsKey, json);
  }
}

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

export interface SavedLogo {
  name: string;
  // 残せなかったら undefined
  bytes: Uint8Array | undefined;
}

const inputsKey = "inputs";
// 数 MB になるので、入力のたびに書かないよう分ける
const logoKey = "logo";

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
    // oxlint-disable-next-line unicorn/prefer-code-point -- 1 文字が 1 バイトなので、どちらでも同じ値になる
    bytes[i] = text.charCodeAt(i);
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

// 書き換えられたものや前の版のものもありうるので、項目ごとに確かめ、使えないものだけを既定値にする
export function loadInputs(): Inputs & { logo: SavedLogo | undefined } {
  const saved = parse(read(inputsKey));
  const params = fields(saved["params"]);
  const colors = fields(saved["colors"]);
  const hexes = colorChoices.map(({ hex }) => hex as string);
  const { text } = params;
  const { logoName } = saved;
  const logoText = read(logoKey);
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
    logo:
      typeof logoName === "string"
        ? { name: logoName, bytes: logoText ? toBytes(logoText) : undefined }
        : undefined,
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

import type { NumberRange } from "../model/plateRange";

export type NumberInput = { value: number } | { problem: string };

// 全角の数字と小数点を半角にする
export function halfWidth(text: string): string {
  return text.normalize("NFKC").trim();
}

// 打ち込まれた文字を、params に入れてよい数か、入れられない理由にする。
// タブを後から付けると、いまの値（current）が上限を超えることがある。打ち直しただけで断らないよう、そのまま受け付ける
export function readNumber(text: string, range: NumberRange, current: number): NumberInput {
  const typed = halfWidth(text);
  if (typed === "") {
    return { problem: "数字を入力してください" };
  }
  if (!/^-?(?:\d+\.?\d*|\.\d+)$/u.test(typed)) {
    return { problem: "数字だけを入力してください" };
  }
  const value = Number(typed);
  if (value === current) {
    return { value };
  }
  const { min, max, digits } = range;
  if (value < min || value > max) {
    return { problem: `${min}〜${max} mm で入力してください` };
  }
  if (Number(value.toFixed(digits)) !== value) {
    return { problem: digits ? `小数点以下は ${digits} 桁までです` : "整数で入力してください" };
  }
  return { value };
}

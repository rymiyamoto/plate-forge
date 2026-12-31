import type { Message } from "../model/message";
import type { PlateParams } from "../model/plate";
import { fitsPrimeTower } from "../model/plateSize";
import {
  noTowerSpace,
  noTowerSpaceCode,
  notRaised,
  notRaisedCode,
  unknownWarning,
  warningMessages,
} from "./warningMessages";

interface WarningSource {
  warnings: string[] | undefined;
  params: PlateParams;
  filled: boolean;
  ams: boolean;
}

// コアの警告のほかに、画面が足すもの
const added: Record<string, Message> = {
  [notRaisedCode]: notRaised,
  [noTowerSpaceCode]: noTowerSpace,
};

export function shownCodes({ warnings, params, filled, ams }: WarningSource): string[] {
  if (!warnings) {
    return [];
  }
  return [
    ...warnings,
    ...(filled && params.raiseMm === 0 ? [notRaisedCode] : []),
    // ロゴも文字もなければ 1 色で、プライムタワーは立たない
    ...(filled && ams && !fitsPrimeTower(params) ? [noTowerSpaceCode] : []),
  ];
}

// 知らないコードがいくつあっても、同じ文は 1 つにする
export function messagesOf(codes: readonly string[]): Message[] {
  return [...new Set(codes.map((code) => added[code] ?? warningMessages[code] ?? unknownWarning))];
}

// 指で触る端末か。大きさでは分けず、パソコンの狭い窓では打ち込む欄を出す
export function isTouch(): boolean {
  return matchMedia("(pointer: coarse)").matches;
}

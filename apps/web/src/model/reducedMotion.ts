// 端末の設定で、動きを減らすよう求められている
export const reducedMotion = (): boolean => matchMedia("(prefers-reduced-motion: reduce)").matches;

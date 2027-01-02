import { beforeAll } from "vitest";

const elementName = () => "[object Element]";

// happy-dom の要素の toString は、ブラウザと違って outerHTML を返す。Popper は Window かを見分けるのに
// 何度も呼ぶので、画面全体をマウントするテストでは、時間の多くが文字列を作るのに消える
beforeAll(() => {
  if (typeof Element !== "undefined") {
    Element.prototype.toString = elementName;
  }
});

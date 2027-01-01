import { describe, expect, it } from "vitest";

import { helpTopics } from "../../src/content/helpTopics";

const topics = Object.values(helpTopics);

describe("ヘルプの中身", () => {
  // 前の画面にあった案内を落とさない
  it.each([
    {
      topic: "gcode",
      words: ["積層変更時のG-code", "末尾", "削除せずに", "追加した行だけを削除する"],
    },
    { topic: "gcode", words: ["積層ピッチと1層目の高さは、Bambu Studio の設定と同じ"] },
    { topic: "stand", words: ["別に印刷する", "短い側を手前", "印刷の前に削除する"] },
    { topic: "printer", words: ["AMS での実際の印刷は、まだ確認していない"] },
    { topic: "printer", words: ["サイズを変えていなければ中になる"] },
    { topic: "printer", words: ["A キー（全てをレイアウト）", "プライムタワー"] },
    { topic: "printer", words: ["「その他」タブ", "「有効化」をオフ", "中か小", "仕上がりが少し"] },
    { topic: "size", words: ["A1 mini で印刷できるほぼ最大のサイズ", "180 mm 四方", "170 mm"] },
    { topic: "size", words: ["多色（AMS）の最初のサイズは中", "プライムタワーをオフにする"] },
    { topic: "color", words: ["STL・3MF）には含まれない"] },
    { topic: "area", words: ["自動", "濃い部分", "背景以外"] },
  ] as const)("$topic に $words がある", ({ topic, words }) => {
    for (const word of words) {
      expect(helpTopics[topic].lines.join("\n")).toContain(word);
    }
  });

  it.each(topics)("「$title」は、1 行に 1 つのことを句点なしで書く", ({ title, lines }) => {
    expect(title).not.toBe("");
    expect(lines).not.toStrictEqual([]);
    expect(lines).not.toContain("");
    expect(lines.join("")).not.toContain("。");
  });
});

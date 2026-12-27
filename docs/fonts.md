# 同梱しているフォント

文字入れで選べる 3 書体。中身は変えず、ファイル名にバージョンを入れて `apps/web/public/fonts/` に置き、画面と一緒に公開する。どれも SIL Open Font License 1.1 で、ライセンスの文面を同じ場所に置き、画面からリンクする。

| ファイル名 | バージョン | 元のファイル | SHA-256 |
| --- | --- | --- | --- |
| `MPLUSRounded1c-Bold-1.060.ttf`（既定） | 1.060 | [google/fonts](https://github.com/google/fonts/blob/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl/mplusrounded1c/MPLUSRounded1c-Bold.ttf)（`ba5b6e5`） | `c698330e24aadd0da80cab1f321eee9c052d41b66ef84e7e5379e81fb084a890` |
| `ZenMaruGothic-Bold-1.001.ttf` | 1.001 | [google/fonts](https://github.com/google/fonts/blob/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl/zenmarugothic/ZenMaruGothic-Bold.ttf)（`ba5b6e5`） | `fe24426b9c8b5523a0146a8235c8674eccf0493af354a53ec895c3596d9eb745` |
| `NotoSansJP-Bold-2.004.otf` | 2.004 | [notofonts/noto-cjk](https://github.com/notofonts/noto-cjk/blob/165c01b46ea533872e002e0785ff17e44f6d97d8/Sans/SubsetOTF/JP/NotoSansJP-Bold.otf)（`165c01b`） | `1b0edfb500b73a4fa8a4fcaae1bbbd403994e08e73e3e0da37e70d3853f42c5f` |

ライセンスの文面（`<フォントの名前>-OFL.txt`）は次から作った。

- Zen Maru Gothic: 同じコミットの [OFL.txt](https://github.com/google/fonts/blob/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl/zenmarugothic/OFL.txt) のまま
- M PLUS Rounded 1c: 配布元に OFL.txt がないので、フォントの name テーブルの著作権表示（Copyright 2016 The Rounded M+ Project Authors.）と、上と同じ OFL 1.1 の本文
- Noto Sans JP: noto-cjk の LICENSE（コミット `a99a435`）に著作権表示がないので、フォントの name テーブルの表示（© 2014-2021 Adobe）を先頭に足した

## 差し替えるとき

1 年キャッシュさせるので、中身を変えたら必ずファイル名のバージョンも変える。`apps/web/src/model/font.ts` の名前とサイズ、`apps/web/test/model/font.test.ts` の SHA-256、この表を合わせて直す。

// 画面に出す知らせ。title は何が起きたかの 1 文、details は直し方や詳しい説明で、1 つを 1 行で出す
export interface Message {
  title: string;
  details: string[];
}

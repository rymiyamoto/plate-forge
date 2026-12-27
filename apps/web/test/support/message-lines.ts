import type { Message } from "../../src/model/message";

// 見出しと直し方を、画面に出る順に 1 行ずつ並べる
export function lines(message: Message | undefined): string | undefined {
  return message && [message.title, ...message.details].join("\n");
}

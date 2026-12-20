import { chromium } from "@playwright/test";

// ブラウザが無いと、どのテストも npx playwright install を勧めて落ちるので、先に入れ方を 1 回だけ示す
export default async function globalSetup(): Promise<void> {
  try {
    const browser = await chromium.launch();
    await browser.close();
  } catch (error) {
    const why = String(error).split("\n")[0] ?? "";
    // 入っていないときの Playwright の文言（1.66）
    const missing = why.includes("Executable doesn't exist");
    throw new Error(
      missing
        ? `Chromium が入っていない。make web-e2e-install で入れる: ${why}`
        : `Chromium を起動できない（理由: ${why}）。Linux で OS のライブラリが足りないときは docs/development.md の手順で入れる`,
      { cause: error },
    );
  }
}

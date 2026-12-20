import { chromium } from "@playwright/test";

// ブラウザが無いと、どのテストも npx playwright install を勧めて落ちるので、先に入れ方を 1 回だけ示す
export default async function globalSetup(): Promise<void> {
  try {
    const browser = await chromium.launch();
    await browser.close();
  } catch (error) {
    throw new Error(
      `Chromium を起動できない。make web-e2e-install でブラウザを入れる（Linux で OS のライブラリが足りないときは README の手順）: ${String(error).split("\n")[0]}`,
      { cause: error },
    );
  }
}

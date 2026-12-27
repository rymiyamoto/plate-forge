import { chromium, webkit } from "@playwright/test";
import type { FullConfig } from "@playwright/test";

const browsers = {
  chromium: { label: "Chromium", type: chromium },
  webkit: { label: "WebKit", type: webkit },
} as const;

function isKnown(name: string | undefined): name is keyof typeof browsers {
  return name !== undefined && Object.hasOwn(browsers, name);
}

// ブラウザが無いと、どのテストも npx playwright install を勧めて落ちるので、先に入れ方を 1 回だけ示す
export default async function globalSetup({ projects }: FullConfig): Promise<void> {
  for (const name of new Set(projects.map((p) => p.use.browserName ?? p.use.defaultBrowserType))) {
    if (!isKnown(name)) {
      throw new Error(`global-setup.ts が知らないブラウザ: ${name}`);
    }
    const { label, type } = browsers[name];
    try {
      const browser = await type.launch();
      await browser.close();
    } catch (error) {
      const why = String(error).split("\n")[0] ?? "";
      // 入っていないときの Playwright の文言（1.66）
      const missing = why.includes("Executable doesn't exist");
      throw new Error(
        missing
          ? `${label} が入っていない。make web-e2e-install で入れる: ${why}`
          : `${label} を起動できない（理由: ${why}）。Linux で OS のライブラリが足りないときは docs/development/setup.md の手順で入れる`,
        { cause: error },
      );
    }
  }
}

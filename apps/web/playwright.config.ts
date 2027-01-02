import { defineConfig, devices } from "@playwright/test";
import type { Project } from "@playwright/test";

// 既定は Vite の既定（5173・4173）で動かしている手元のサーバーとぶつけない番号。
// コマンドと URL に埋め込むので、数字だけを受け付ける
function e2ePort(raw: string | undefined): number {
  if (raw === undefined || raw === "") {
    return 4319;
  }
  const n = /^\d{1,5}$/u.test(raw) ? Number(raw) : Number.NaN;
  if (!(n >= 1 && n <= 65_535)) {
    throw new Error(`E2E_PORT は 1〜65535 の数字にする: ${raw}`);
  }
  return n;
}

const projects: Project[] = [
  // 画面の細かい確認は、すべてこちらで実行する
  { name: "chromium", use: { ...devices["Desktop Chrome"] } },
  // iPhone の Safari で崩れやすい、指の操作と保存までの流れだけを、同じエンジンの WebKit で確かめる。
  // 本物の iPhone ではないので、下から出るキーボードや、伸び縮みする上下のバーは確かめられない
  {
    name: "iphone",
    use: { ...devices["iPhone 17"] },
    testMatch: ["phone.spec.ts", "touch.spec.ts"],
  },
];

// 渡さなければ、すべて実行する。--project で絞ると、global-setup.ts からは絞ったことが見えない
function chosenProjects(name: string | undefined): Project[] {
  if (name === undefined || name === "") {
    return projects;
  }
  const chosen = projects.filter((p) => p.name === name);
  if (chosen.length === 0) {
    const names = projects.map((p) => p.name).join("・");
    throw new Error(`E2E_PROJECT は ${names} のどれかにする: ${name}`);
  }
  return chosen;
}

const port = e2ePort(process.env["E2E_PORT"]);
// make web-e2e が $(NPM) を渡す
const npm = process.env["E2E_NPM"] || "npm";
// localhost は ::1 と 127.0.0.1 のどちらにもなりうるので、待ち先と開く先を 1 つに決める
const origin = `http://127.0.0.1:${port}`;
const inCI = Boolean(process.env["CI"]);

export default defineConfig({
  testDir: "e2e",
  globalSetup: "./e2e/global-setup.ts",
  // コアの WASM の読み込みと Worker の起動を含む
  timeout: 30_000,
  expect: { timeout: 10_000 },
  fullyParallel: true,
  // 手元でも only を残したまま通さない
  forbidOnly: true,
  // やり直すのは CI で失敗時のトレースを取るため（trace: on-first-retry）。やり直して通っても flaky として落とす
  retries: inCI ? 1 : 0,
  failOnFlakyTests: inCI,
  reporter: [["list"], ["html", { open: "never" }]],
  use: {
    baseURL: origin,
    trace: "on-first-retry",
    screenshot: "only-on-failure",
  },
  projects: chosenProjects(process.env["E2E_PROJECT"]),
  webServer: {
    // 配信用のビルド（.cloudflare/output）を Workers のランタイムで開く。ビルドは make web-e2e がする
    command: `${npm} run preview -- --host 127.0.0.1 --port ${port} --strictPort`,
    url: `${origin}/`,
    // 別のサーバーの古いビルドを試さないよう、自分で立てたものだけを使う（番号が使われていたら --strictPort で止まる）
    reuseExistingServer: false,
  },
});

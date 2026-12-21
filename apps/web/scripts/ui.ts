// tools/internal/ui（Go の道具）と同じ形で手順と結果を出す。
// 端末のときは「[2/5] ✅ …」「❌ …」、CI のログやファイルへの出力では色と絵文字が化けるので OK・NG にする
export type Env = Record<string, string | undefined>;
export type Write = (s: string) => void;

const reset = "\u001B[0m";
const red = "\u001B[31m";
const green = "\u001B[32m";
const dim = "\u001B[2m";

// NO_COLOR は https://no-color.org/ に合わせ、空でない値のときだけ効かせる
export function decorated(isTerminal: boolean, env: Env): boolean {
  return isTerminal && (env.NO_COLOR ?? "") === "";
}

export interface Steps {
  // problems が無ければ true を返す
  report: (title: string, problems: string[]) => boolean;
}

export interface Printer {
  steps: (total: number) => Steps;
  succeed: (msg: string) => void;
  fail: (msg: string) => void;
  // 手順の合間の知らせ。印を付けずにそのまま出す
  say: (msg: string) => void;
}

// 結果の行は out に、落ちた理由は errOut に書く（標準出力を捨てても理由が見えるようにする）
export function printer(out: Write, errOut: Write, deco: boolean): Printer {
  const paint = (color: string, s: string) => (deco ? `${color}${s}${reset}` : s);
  const mark = (ok: boolean) => {
    if (!deco) {
      return ok ? "OK" : "NG";
    }
    return ok ? paint(green, "✅") : paint(red, "❌");
  };
  return {
    steps: (total) => {
      let done = 0;
      return {
        report: (title, problems) => {
          done++;
          const ok = problems.length === 0;
          out(`[${done}/${total}] ${mark(ok)} ${title}\n`);
          // 理由が複数行でも手順の見出しと見分けが付くよう、行ごとに字下げする
          for (const l of problems.flatMap((p) => p.split("\n"))) {
            errOut(`      ${paint(dim, l)}\n`);
          }
          return ok;
        },
      };
    },
    succeed: (msg) => out(`${mark(true)} ${msg}\n`),
    fail: (msg) => errOut(`${mark(false)} ${msg}\n`),
    say: (msg) => out(`${msg}\n`),
  };
}

// 標準出力と標準エラーのどちらかが端末でなければ（パイプやファイル）飾らない
const write = (stream: NodeJS.WriteStream) => (s: string) => {
  stream.write(s);
};

export function stdPrinter(env: Env): Printer {
  return printer(
    write(process.stdout),
    write(process.stderr),
    decorated(process.stdout.isTTY === true && process.stderr.isTTY === true, env),
  );
}

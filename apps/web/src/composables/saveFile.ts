import type { ExportFormat } from "../model/plate";

// ブラウザはクリックのあとで読みに来るので、すぐに解放すると保存に失敗することがある
const revokeDelayMs = 60_000;

export function exportFileName(logoName: string | undefined, format: ExportFormat): string {
  // 台座は、どのロゴのプレートでも同じ形
  if (format === "stand") {
    return "stand.stl";
  }
  return `${logoName?.replace(/\.[^.]*$/u, "") || "plate"}.${format}`;
}

export function saveFile(name: string, data: Uint8Array<ArrayBuffer>): void {
  const url = URL.createObjectURL(new Blob([data], { type: "application/octet-stream" }));
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), revokeDelayMs);
}

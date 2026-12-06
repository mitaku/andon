// 報告の開き方（ADR-0064 決めたこと 18・22）。報告の面が返すヘッダと、一覧の面の画面が報告をどう開くかを、この1つの表で決める。
//   frame     一覧の面の枠（iframe）の中に出す（HTML・Markdown・テキスト・画像）
//   tab       署名付き URL を新しいタブで開く（PDF。iOS は枠の中の PDF を1ページしか出さない）
//   download  Content-Disposition: attachment で返し、画面はダウンロードの口を出す（ほかの形式）
// 形式はアップロードの Content-Type で決める（拡張子から決めるのはセルの側）。

export type OpenAs = "frame" | "tab" | "download";

// Map で引く（素のオブジェクトだと "constructor" などの型名が prototype に当たり、ダウンロードをすり抜ける）
const OPEN_AS = new Map<string, OpenAs>(Object.entries({
  "text/html": "frame",
  "text/markdown": "frame",
  "text/plain": "frame",
  "image/png": "frame",
  "image/jpeg": "frame",
  "image/gif": "frame",
  "image/webp": "frame",
  "image/svg+xml": "frame",
  "application/pdf": "tab",
} satisfies Record<string, OpenAs>));

// baseType: "text/html; charset=utf-8" を "text/html" にする
export function baseType(contentType: string): string {
  return (contentType.split(";")[0] ?? "").trim().toLowerCase();
}

export function openAs(contentType: string): OpenAs {
  return OPEN_AS.get(baseType(contentType)) ?? "download";
}

// ダウンロードの形式ごとの拡張子。報告の名前は拡張子を持たず（andon file publish が落とす）、Content-Disposition にファイル名を
// 付けるとブラウザは形式から拡張子を足さないので、報告の面が足す。セルの andon が決める形式（internal/tray の ContentType）と、
// よく上がる形式を並べる。ここに無い形式（application/octet-stream など）は足さない
const DOWNLOAD_EXT = new Map<string, string>(Object.entries({
  "application/json": ".json",
  "text/css": ".css",
  "text/javascript": ".js",
  "application/javascript": ".js",
  "image/avif": ".avif",
  "font/woff": ".woff",
  "font/woff2": ".woff2",
  "font/ttf": ".ttf",
  "font/otf": ".otf",
  "text/csv": ".csv",
  "text/xml": ".xml",
  "application/xml": ".xml",
  "application/zip": ".zip",
  "application/gzip": ".gz",
  "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": ".xlsx",
  "application/vnd.openxmlformats-officedocument.wordprocessingml.document": ".docx",
  "application/vnd.openxmlformats-officedocument.presentationml.presentation": ".pptx",
}));

// fileExt: 元のファイル名の拡張子（"." と英数字 1〜16 字）。拡張子の無い名前・"." で始まるだけの名前（.env）は空
export function fileExt(file: string): string {
  const m = /\.[A-Za-z0-9]{1,16}$/.exec(file);
  return m && m.index > 0 ? m[0] : "";
}

// downloadName: 報告の名前に拡張子が末尾に無ければ足す（大文字と小文字は区別しない）。拡張子は形式から決まるもの、
// 決まらなければ（application/octet-stream など）セルが送った元のファイル名（file）のもの。どちらも無ければ足さない
export function downloadName(name: string, contentType: string, file?: string): string {
  const ext = DOWNLOAD_EXT.get(baseType(contentType)) ?? fileExt(file ?? "");
  return ext && !name.toLowerCase().endsWith(ext.toLowerCase()) ? name + ext : name;
}

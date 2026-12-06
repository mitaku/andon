// アップロードの口（ADR-0064 決めたこと 15）。約束の見本は contract/upload-v1.json。
//   PUT /v1/reports/<プロジェクト>/<名前>  本文はファイルの中身。プロジェクトが無いときは "-"
//     Content-Type    中身の種類（必須）
//     X-Tray-Kind     publish・digest・report（必須）
//     X-Tray-Title    タイトル。UTF-8 をパーセントで符号化（必須）
//     X-Tray-Sha256   本文の sha256 の16進（必須。本文と合わなければ断る）
//     X-Tray-Filename 元のファイル名（拡張子つき）。UTF-8 をパーセントで符号化（任意。送らない前のバージョンのセルも通る。
//                     名前と同じ線で読めなければ断る）。報告の面が、形式から拡張子が決まらない中身のファイル名に拡張子を足す
//   答え: {"url": 開く URL, "version": バージョンの番号, "bumped": バージョンが上がったか}
//   GET /v1/meta  tray のバージョン
//   GET /v1/stats?days=<1〜90>  そのセルの直近の日数に上がった枚数と開いた枚数（andon tray status。既定 7 日）
//     答え: {"days": 日数, "uploaded": 上げた回数（バージョンを上げた回）, "opened": 開いた報告の数}
// セルは呼ぶ側が決める（Cloudflare の tray は API キー〈src/upload.ts〉、ローカルの tray はセルの名前〈src/local-upload.ts〉）。
// 本文にセルの名前を書かせない。欄は足すだけで変え、消すか意味を変えるときは /v2/ を足す。

import pkg from "../../package.json";
import type { UploadEnv } from "./env";
import { error, json, randomHex, sha256Hex } from "./http";
import { decodeHeader, decodeName, FILE_META, NAME_META, objectKey, segments } from "./names";

export const MAX_BYTES = 20 * 1024 * 1024;
export const KINDS = ["publish", "digest", "report"] as const;

export function meta(): Response {
  return json({ version: pkg.version });
}

// cellForKey: Authorization: Bearer の鍵からセルを引く。失効した鍵・知らない鍵は null
export async function cellForKey(req: Request, db: D1Database): Promise<string | null> {
  const m = /^Bearer ([A-Za-z0-9_-]{16,200})$/.exec(req.headers.get("Authorization") ?? "");
  if (!m) return null;
  const hash = await sha256Hex(m[1] as string);
  const r = await db.prepare("SELECT cell FROM keys WHERE hash = ?1 AND revoked_at IS NULL").bind(hash).first<{ cell: string }>();
  return r?.cell ?? null;
}

async function put(req: Request, env: UploadEnv, cell: string, project: string, name: string, now: number) {
  const kind = req.headers.get("X-Tray-Kind");
  if (!kind || !(KINDS as readonly string[]).includes(kind)) return error(400, "kind", "X-Tray-Kind は publish・digest・report のどれか");
  const title = decodeHeader(req.headers.get("X-Tray-Title"));
  if (title === null) return error(400, "title", "X-Tray-Title が無いか読めない");
  const rawFile = req.headers.get("X-Tray-Filename");
  const file = rawFile === null ? null : decodeName(rawFile);
  if (rawFile !== null && file === null) return error(400, "filename", "X-Tray-Filename が読めない");
  const contentType = req.headers.get("Content-Type");
  if (!contentType) return error(400, "content_type", "Content-Type が無い");
  const want = req.headers.get("X-Tray-Sha256");
  if (!want || !/^[0-9a-f]{64}$/.test(want)) return error(400, "sha256", "X-Tray-Sha256 が無いか16進の64字でない");
  const declared = Number(req.headers.get("Content-Length") ?? "0");
  if (declared > MAX_BYTES) return error(413, "too_large", "20 MiB を超える");
  const body = await req.arrayBuffer();
  if (body.byteLength > MAX_BYTES) return error(413, "too_large", "20 MiB を超える");
  if ((await sha256Hex(body)) !== want) return error(400, "sha256", "X-Tray-Sha256 が本文と合わない");

  // id だけを先に取る（version 0 の行は一覧に出ない）。同じ組が在れば、その id を使う
  await env.DB.prepare(
    `INSERT INTO reports (id, cell, project, name, updated_at) VALUES (?1, ?2, ?3, ?4, ?5)
     ON CONFLICT (cell, project, name) DO NOTHING`,
  )
    .bind(randomHex(), cell, project, name, now)
    .run();
  const cur = await env.DB.prepare("SELECT id, sha256, version, file FROM reports WHERE cell = ?1 AND project = ?2 AND name = ?3")
    .bind(cell, project, name)
    .first<{ id: string; sha256: string; version: number; file: string }>();
  if (!cur) return error(500, "internal", "報告の行を作れない");
  const url = `${env.LIST_ORIGIN}/r/${cur.id}`;
  // 中身が同じ出し直しはバージョンを上げない（読み終えた物を未読に戻さない）。D1 が指す中身が R2 に無ければ（重なった
  // 上げ直しの掃除が消したあと）置き直す
  if (cur.version > 0 && cur.sha256 === want) {
    // 前のバージョンが置いた中身（名前を持たない）も、出し直しで名前を持たせる。形式は D1 と揃った置いてある方を残す。
    // 元のファイル名は、送られれば D1 と中身の両方を替え、送らない前のバージョンのセルなら D1 の値のまま
    if (file !== null && file !== (cur.file ?? "")) {
      await env.DB.prepare("UPDATE reports SET file = ?2 WHERE id = ?1 AND sha256 = ?3").bind(cur.id, file, want).run();
    }
    await settleMeta(env, cur.id, want, body, { contentType });
    return json({ url, version: cur.version, bumped: false });
  }
  const meta = { httpMetadata: { contentType }, customMetadata: contentMeta(name, file ?? "") };

  // R2 は中身ごとのキー（<id>/<sha256>）に先に書き、あとで D1 の sha256 とバージョンを1つの文で切り替える。同じ名前への上げが
  // 重なっても、D1 が指す sha256 の中身は R2 に必ず在り、タイトルや形式と食い違わない。前の中身は、切り替えたあとに dropOld が消す
  await env.BUCKET.put(objectKey(cur.id, want), body, meta);
  const up = await env.DB.prepare(
    `UPDATE reports SET version = version + 1, sha256 = ?2, title = ?3, kind = ?4, content_type = ?5, size = ?6, updated_at = ?7, file = ?8
     WHERE id = ?1 RETURNING version`,
  )
    .bind(cur.id, want, title, kind, contentType, body.byteLength, now, file ?? "")
    .first<{ version: number }>();
  if (!up) return error(500, "internal", "バージョンを上げられない");
  await env.DB.prepare("INSERT INTO uploads (report_id, version, at) VALUES (?1, ?2, ?3)").bind(cur.id, up.version, now).run();
  // 切り替えたあとに、指す中身が R2 に在り、D1 と同じ名前と元のファイル名を持つかを確かめる。重なった上げ直しの掃除が、置いてから
  // 切り替えるまでの間に消していれば置き直す
  await settleMeta(env, cur.id, want, body, meta.httpMetadata);
  await dropOld(env, cur.id, want, now);
  return json({ url, version: up.version, bumped: true });
}

// contentMeta: R2 の中身の custom metadata。報告の名前と、空でなければ元のファイル名
function contentMeta(name: string, file: string): Record<string, string> {
  return file ? { [NAME_META]: name, [FILE_META]: file } : { [NAME_META]: name };
}

// SETTLE_TRIES: settleMeta が書き直す回数の上限。重なった出し直しが D1 を替え続けても止まる（揃わなければ次の上げ直しで揃う）
const SETTLE_TRIES = 8;

// settleMeta: D1 が中身 sha を指す間、R2 のその中身を、D1 の今の報告の名前と元のファイル名で置く。R2 に無ければ置き直す（形式は
// missing。その上げの Content-Type か、掃除が読んだ中身の形式）。在れば形式は置いてある方を残し、名前と元のファイル名だけを揃える。
// 書いたあとに D1 と R2 を読み直し、違えば（重なった同じ中身の出し直しが D1 の元のファイル名を替えた）書き直す。D1 を替える側も
// 替えたあとにここを通るので、R2 へ最後に書いた側は書いたあとの D1 を読み、どの順で重なっても最後は D1 と R2 が揃う。
// D1 が別の中身を指したら何もしない（指す中身の上げが揃える）
async function settleMeta(env: UploadEnv, id: string, sha: string, body: ArrayBuffer, missing: R2HTTPMetadata | undefined) {
  for (let i = 0; i < SETTLE_TRIES; i++) {
    const row = await env.DB.prepare("SELECT sha256, name, file FROM reports WHERE id = ?1")
      .bind(id)
      .first<{ sha256: string; name: string; file: string }>();
    if (!row || row.sha256 !== sha) return;
    const file = row.file ?? "";
    const had = await env.BUCKET.head(objectKey(id, sha));
    if (had && had.customMetadata?.[NAME_META] === row.name && (had.customMetadata?.[FILE_META] ?? "") === file) return;
    await env.BUCKET.put(objectKey(id, sha), body, { httpMetadata: had ? had.httpMetadata : missing, customMetadata: contentMeta(row.name, file) });
  }
}

// OLD_CONTENT_MS: 上げ直しで指されなくなった前の中身を、R2 に置いてから何ミリ秒で消すか（1日）。
// 署名付き URL（5分）で開きかけた前の中身と、同じ名前へ重なって上がった中身（D1 が指す前に R2 に在る）を消さない幅
export const OLD_CONTENT_MS = 24 * 60 * 60 * 1000;

// dropOld: 同じ報告の前の中身のうち、R2 に置いてから OLD_CONTENT_MS を過ぎたものを消す。上げ直しのたびに、その報告の分だけを見る
// （定期の処理を持たない）。消せなくても上げは成り立つ（次の上げ直しでまた消す）。
// R2 の delete は条件を付けられないので、同じ報告へ前の中身に戻す上げ直しが重なると、消す中身が D1 の指す物になりうる。
// 中身を読んでから消し、消したあとで D1 を読み直して、指す物を消していたら置き直す。上げ直しの側も、D1 を切り替えたあとに
// 中身が在るかを確かめて置き直す。どちらが後に動いても、後の側が消えたのを見る。
// 置き直す中身の名前と元のファイル名は、読んだ中身でなく D1 から写す（settleMeta）。読んだあとに同じ中身の上げ直しが名前付きで
// 置き直していても、読んだ中身は前のバージョンが置いた名前の無い写しのことがある。D1 を読んだあとに同じ中身の出し直しが元の
// ファイル名を替えても、settleMeta が書いたあとに D1 を読み直して揃える
async function dropOld(env: UploadEnv, id: string, keep: string, now: number) {
  try {
    const listed = await env.BUCKET.list({ prefix: `${id}/` });
    const old = listed.objects
      .filter((o) => o.key !== objectKey(id, keep) && now - o.uploaded.getTime() > OLD_CONTENT_MS)
      .map((o) => o.key);
    for (const key of old) {
      const obj = await env.BUCKET.get(key);
      if (!obj) continue;
      const body = await obj.arrayBuffer();
      await env.BUCKET.delete(key);
      await settleMeta(env, id, key.slice(id.length + 1), body, obj.httpMetadata);
    }
  } catch {
    // 掃除の失敗で上げを落とさない
  }
}

const DAY_MS = 24 * 60 * 60 * 1000;

async function stats(req: Request, env: UploadEnv, cell: string, now: number): Promise<Response> {
  const raw = new URL(req.url).searchParams.get("days") ?? "7";
  if (!/^[0-9]{1,2}$/.test(raw) || Number(raw) < 1 || Number(raw) > 90) return error(400, "days", "days は 1〜90");
  const days = Number(raw);
  const since = now - days * DAY_MS;
  const up = await env.DB.prepare(
    "SELECT COUNT(*) AS n FROM uploads u JOIN reports r ON r.id = u.report_id WHERE r.cell = ?1 AND u.at >= ?2",
  )
    .bind(cell, since)
    .first<{ n: number }>();
  const op = await env.DB.prepare(
    "SELECT COUNT(DISTINCT o.report_id) AS n FROM opens o JOIN reports r ON r.id = o.report_id WHERE r.cell = ?1 AND o.at >= ?2",
  )
    .bind(cell, since)
    .first<{ n: number }>();
  return json({ days, uploaded: up?.n ?? 0, opened: op?.n ?? 0 });
}

// uploadAPI: セルが決まったあとの要求に答える。now は検査が時刻を決めるための口
export async function uploadAPI(req: Request, env: UploadEnv, cell: string, now = Date.now()): Promise<Response> {
  const seg = segments(new URL(req.url).pathname);
  if (seg[0] !== "v1") return error(404, "not_found", "無い");
  if (seg.length === 2 && seg[1] === "meta") return req.method === "GET" ? meta() : error(405, "method", "GET だけ");
  if (seg.length === 2 && seg[1] === "stats") return req.method === "GET" ? stats(req, env, cell, now) : error(405, "method", "GET だけ");
  if (seg.length === 4 && seg[1] === "reports") {
    if (req.method !== "PUT") return error(405, "method", "PUT だけ");
    const project = decodeName(seg[2] ?? "");
    const name = decodeName(seg[3] ?? "");
    if (project === null) return error(400, "project", "プロジェクトの名前を読めない");
    if (name === null) return error(400, "name", "報告の名前を読めない");
    return put(req, env, cell, project, name, now);
  }
  return error(404, "not_found", "無い");
}

// アップロードの口（受け入れ条件 11・14）
import { env } from "cloudflare:test";
import { describe, expect, it } from "vitest";
import contract from "../contract/upload-v1.json";
import { sha256Hex } from "../src/lib/http";
import { listAPI } from "../src/lib/list-api";
import { viewFace } from "../src/lib/view-face";
import { OLD_CONTENT_MS, uploadAPI } from "../src/lib/upload-api";
import upload from "../src/upload";
import { signedURL } from "../src/lib/sign";
import { LIST_ORIGIN, listEnv, putKey, putRequest, SIGNING_KEY, UPLOAD_ORIGIN, uploadEnv, VIEW_ORIGIN, viewEnv } from "./helpers";

async function send(req: Request) {
  const res = await upload.fetch(req, uploadEnv());
  return { status: res.status, body: (await res.json()) as Record<string, unknown> };
}

async function rows(project = "andon", name?: string) {
  const q = name
    ? env.DB.prepare("SELECT * FROM reports WHERE project = ?1 AND name = ?2 ORDER BY cell").bind(project, name)
    : env.DB.prepare("SELECT * FROM reports WHERE project = ?1 ORDER BY cell").bind(project);
  return (await q.all<{ id: string; cell: string; version: number; sha256: string }>()).results;
}

describe("約束の見本", () => {
  it("見本の要求が通り、答えの欄が見本と同じ形", async () => {
    await putKey("c1", "tray_contractkey000000");
    const r = contract.request;
    const headers = { ...r.headers, ...r.optional_headers, Authorization: "Bearer tray_contractkey000000" };
    const res = await upload.fetch(
      new Request(`${UPLOAD_ORIGIN}${r.path}`, { method: r.method, headers, body: r.body }),
      uploadEnv(),
    );
    expect(res.status).toBe(contract.response.status);
    const body = (await res.json()) as Record<string, unknown>;
    const want = contract.response.body as Record<string, unknown>;
    expect(Object.keys(body).sort()).toEqual(Object.keys(want).sort());
    for (const [k, v] of Object.entries(want)) expect(typeof body[k], k).toBe(typeof v);
    expect(body.version).toBe(1);
    expect(body.bumped).toBe(true);
    expect(String(body.url)).toMatch(/^https:\/\/tray\.example\.com\/r\/[0-9a-f]{32}$/);
    const [row] = await rows("andon", "2026-11-27-週の報告");
    expect(row?.cell).toBe("c1");
    // 任意の欄の元のファイル名は、D1 と中身の両方に残る
    const file = decodeURIComponent(r.optional_headers["X-Tray-Filename"]);
    const got = await env.DB.prepare("SELECT id, sha256, file FROM reports WHERE cell = 'c1'").first<{ id: string; sha256: string; file: string }>();
    expect(got?.file).toBe(file);
    expect((await env.BUCKET.head(`${got?.id}/${got?.sha256}`))?.customMetadata?.file).toBe(file);
  });

  // 見本の任意の欄は、送らない前のバージョンのセルも通る（消しても 200 で、元のファイル名を持たない）
  for (const field of Object.keys(contract.request.optional_headers)) {
    it(`任意の欄 ${field} が無くても通る`, async () => {
      await putKey("c1", "tray_contractkey000000");
      const r = contract.request;
      const headers: Record<string, string> = { ...r.headers, Authorization: "Bearer tray_contractkey000000" };
      const res = await send(new Request(`${UPLOAD_ORIGIN}${r.path}`, { method: r.method, headers, body: r.body }));
      expect(res.status).toBe(200);
      const got = await env.DB.prepare("SELECT id, sha256, file FROM reports WHERE cell = 'c1'").first<{ id: string; sha256: string; file: string }>();
      expect(got?.file).toBe("");
      expect((await env.BUCKET.head(`${got?.id}/${got?.sha256}`))?.customMetadata).toEqual({ name: "2026-11-27-週の報告" });
    });
  }

  // 見本の要求の欄はどれも要る。1つ消すと断る（見本の欄を消すと、この検査が落ちる）
  for (const field of Object.keys(contract.request.headers).filter((h) => h !== "Authorization")) {
    it(`要求の欄 ${field} が無ければ断る`, async () => {
      await putKey("c1", "tray_contractkey000000");
      const r = contract.request;
      const headers: Record<string, string> = { ...r.headers, ...r.optional_headers, Authorization: "Bearer tray_contractkey000000" };
      delete headers[field];
      const req = new Request(`${UPLOAD_ORIGIN}${r.path}`, { method: r.method, headers, body: r.body });
      // Request は本文から Content-Type を補うので、消したことを確かめる
      if (field === "Content-Type") req.headers.delete("Content-Type");
      expect((await send(req)).status).toBe(400);
    });
  }
});

describe("鍵（受け入れ条件 11）", () => {
  it("鍵の無い要求を断る", async () => {
    const res = await send(await putRequest({ name: "a", body: "x" }));
    expect(res.status).toBe(401);
    expect(await rows()).toHaveLength(0);
  });

  it("知らない鍵を断る", async () => {
    await putKey("c1", "tray_known000000000000");
    const res = await send(await putRequest({ name: "a", body: "x", key: "tray_unknown0000000000" }));
    expect(res.status).toBe(401);
  });

  it("失効させた鍵を断る", async () => {
    await putKey("c1", "tray_revoked0000000000", true);
    const res = await send(await putRequest({ name: "a", body: "x", key: "tray_revoked0000000000" }));
    expect(res.status).toBe(401);
    expect(await rows()).toHaveLength(0);
  });

  it("あるセルの鍵で、別のセルの報告を上書きできない", async () => {
    await putKey("c1", "tray_cellone0000000000");
    await putKey("c2", "tray_celltwo0000000000");
    const a = await send(await putRequest({ name: "same", body: "c1 の中身", key: "tray_cellone0000000000" }));
    expect(a.status).toBe(200);
    const b = await send(await putRequest({ name: "same", body: "c2 の中身", key: "tray_celltwo0000000000" }));
    expect(b.status).toBe(200);
    expect(b.body.version).toBe(1);
    const got = await rows("andon", "same");
    expect(got.map((r) => [r.cell, r.version])).toEqual([
      ["c1", 1],
      ["c2", 1],
    ]);
    const c1 = got.find((r) => r.cell === "c1");
    expect(await (await env.BUCKET.get(`${c1?.id}/${c1?.sha256}`))?.text()).toBe("c1 の中身");
  });
});

describe("バージョン", () => {
  it("同じ中身はバージョンを上げず、違う中身は上げる", async () => {
    await putKey("c1", "tray_versions000000000");
    const key = "tray_versions000000000";
    const first = await send(await putRequest({ name: "v", body: "1", key }));
    const same = await send(await putRequest({ name: "v", body: "1", key }));
    const next = await send(await putRequest({ name: "v", body: "2", key }));
    expect([first.body.version, first.body.bumped]).toEqual([1, true]);
    expect([same.body.version, same.body.bumped]).toEqual([1, false]);
    expect([next.body.version, next.body.bumped]).toEqual([2, true]);
    expect(first.body.url).toBe(next.body.url);
    const ups = await env.DB.prepare("SELECT version FROM uploads ORDER BY version").all<{ version: number }>();
    expect(ups.results.map((u) => u.version)).toEqual([1, 2]);
  });

  it("同じ名前へ違う中身を並行に上げても、開いて読む中身は D1 が記録した中身と同じ", async () => {
    const key = "tray_race00000000000000";
    await putKey("c1", key);
    // 食い違いが残る順を作る: A の R2 の書き込み → B の R2 の書き込みと D1 の更新 → A の D1 の更新。
    // R2 と D1 の口を包み、A の書き込みが終わったら B を送り、A の更新は B の更新が終わるまで待たせる
    const shaA = await sha256Hex("# A");
    const shaB = await sha256Hex("# B");
    let aPut!: () => void;
    let bUpdated!: () => void;
    const aPutDone = new Promise<void>((ok) => (aPut = ok));
    const bUpdateDone = new Promise<void>((ok) => (bUpdated = ok));
    const bucket = new Proxy(env.BUCKET, {
      get(target, prop) {
        if (prop !== "put") return Reflect.get(target, prop).bind(target);
        return async (k: string, value: ArrayBuffer, opts?: R2PutOptions) => {
          const r = await target.put(k, value, opts);
          if (new TextDecoder().decode(value) === "# A") aPut();
          return r;
        };
      },
    });
    const db = new Proxy(env.DB, {
      get(target, prop) {
        if (prop !== "prepare") return Reflect.get(target, prop).bind(target);
        return (sql: string) => {
          const stmt = target.prepare(sql);
          if (!sql.startsWith("UPDATE reports SET version")) return stmt;
          return {
            bind: (...args: unknown[]) => {
              const bound = stmt.bind(...args);
              return {
                first: async <T>() => {
                  if (args[1] === shaA) await bUpdateDone;
                  const r = await bound.first<T>();
                  if (args[1] === shaB) bUpdated();
                  return r;
                },
              };
            },
          };
        };
      },
    });
    const racing = { ...uploadEnv(), DB: db, BUCKET: bucket };
    const sendRacing = async (body: string) => {
      const res = await upload.fetch(await putRequest({ name: "race", title: body.slice(2), body, key }), racing);
      return { status: res.status, body: (await res.json()) as Record<string, unknown> };
    };
    const a = sendRacing("# A");
    await aPutDone;
    const [ra, rb] = await Promise.all([a, sendRacing("# B")]);
    expect([ra.status, rb.status]).toEqual([200, 200]);

    const id = String(ra.body.url).split("/").pop() as string;
    const row = await env.DB.prepare("SELECT sha256, title FROM reports WHERE id = ?1").bind(id).first<{ sha256: string; title: string }>();
    expect([row?.title, row?.sha256]).toEqual(["A", shaA]);
    const open = await listAPI(
      new Request(`${LIST_ORIGIN}/api/reports/${id}/open`, { method: "POST", headers: { Origin: LIST_ORIGIN } }),
      listEnv(),
    );
    const { url } = (await open.json()) as { url: string };
    const page = await (await viewFace(new Request(url), viewEnv())).text();
    expect(page, "D1 は A を記録したのに、読めた中身が違う").toContain("<h1>A</h1>");
    // 同じ中身の出し直しは、読めている中身のまま上げない
    const again = await send(await putRequest({ name: "race", title: "A", body: "# A", key }));
    expect(again.body.bumped).toBe(false);
  });
});

describe("前の中身の掃除", () => {
  const keys = async (id: string) => (await env.BUCKET.list({ prefix: `${id}/` })).objects.map((o) => o.key).sort();
  const at = async (name: string, body: string, now: number, project = "andon") => {
    const res = await uploadAPI(await putRequest({ project, name, body }), uploadEnv(), "c1", now);
    return String(((await res.json()) as { url: string }).url).split("/").pop() as string;
  };

  it("上げ直すと、同じ報告の前の中身のうち R2 に置いてから1日を過ぎたものだけを消す", async () => {
    const t = Date.now();
    const id = await at("clean", "1", t);
    const other = await at("clean", "x", t, "other");
    await at("clean", "2", t);
    const [s1, s2, s3, s4] = await Promise.all(["1", "2", "3", "4"].map((b) => sha256Hex(b)));
    expect(await keys(id), "置いたばかりの前の中身は残す").toEqual([`${id}/${s1}`, `${id}/${s2}`].sort());
    await at("clean", "3", t + OLD_CONTENT_MS - 60_000);
    expect(await keys(id), "1日に満たない前の中身は残す").toEqual([`${id}/${s1}`, `${id}/${s2}`, `${id}/${s3}`].sort());
    await at("clean", "4", t + OLD_CONTENT_MS + 60_000);
    expect(await keys(id), "1日を過ぎた前の中身を消し、今の中身は残す").toEqual([`${id}/${s4}`]);
    expect(await keys(other), "ほかの報告の中身には触れない").toHaveLength(1);
    // 同じ中身の出し直しはバージョンを上げず、何も消さない
    await at("clean", "4", t + 3 * OLD_CONTENT_MS);
    expect(await keys(id)).toEqual([`${id}/${s4}`]);
  });

  // 同じ報告への上げ直し A（中身 Z）と B（1日より前の中身 X へ戻すか、新しい中身 W）が重なる。B が割り込む所:
  //   list: A の掃除が一覧を読んだ直後。delete-before: A が R2 から消す直前（D1 を読んだあと）。delete-after: A が消した直後。
  //   b-put: B が R2 に置いた直後で、D1 を切り替える前（そこで A が全部を済ませる）。
  //   get: A の掃除が中身 X を読んだ直後（消す前。消す順によらず X の所で割り込む）
  // どの順でも、終わったとき D1 が指す中身が R2 に在り、報告の名前と D1 が指す上げの元のファイル名を持つ。
  // old: 中身 X を前のバージョンの口が置いた形（名前も元のファイル名も持たない）にしておく。掃除が名前の無い X を読んだあとに
  // B が X を名前付きで置き直し、掃除が消して置き直すと、読んだ写しのままでは名前が消える
  const points = ["list", "get", "delete-before", "delete-after", "b-put"] as const;
  for (const old of [false, true]) for (const back of ["X", "W"]) {
    for (const point of points) {
      it(`上げ直し（${back}）が掃除の ${point} に重なっても、D1 が指す中身は R2 に在る${old ? "（X は前のバージョンが名前なしで置いた）" : ""}`, async () => {
        const t = Date.now();
        const name = `race-${back}-${point}${old ? "-old" : ""}`;
        const id = await at(name, "X", t);
        const xKey = `${id}/${await sha256Hex("X")}`;
        if (old) {
          const k = xKey;
          await env.BUCKET.put(k, "X", { httpMetadata: { contentType: "text/markdown; charset=utf-8" } });
          expect((await env.BUCKET.head(k))?.customMetadata).toEqual({});
        }
        await at(name, "Y", t + 60_000);
        const late = t + 2 * OLD_CONTENT_MS;
        let raced = false;
        const hook = (run: () => Promise<unknown>) => async () => {
          if (raced) return;
          raced = true;
          await run();
        };
        const runB = hook(async () => uploadAPI(await putRequest({ name, body: back, file: `${back}.csv` }), uploadEnv(), "c1", late));
        const runA = hook(async () => uploadAPI(await putRequest({ name, body: "Z", file: "Z.csv" }), uploadEnv(), "c1", late));
        const proxied = (around: Record<string, (target: R2Bucket, args: unknown[]) => Promise<unknown>>) =>
          new Proxy(env.BUCKET, {
            get(target, prop) {
              const f = around[String(prop)];
              if (f) return (...args: unknown[]) => f(target, args);
              return Reflect.get(target, prop).bind(target);
            },
          });
        if (point === "b-put") {
          const bucket = proxied({
            put: async (target, args) => {
              const r = await (target.put as (...a: unknown[]) => Promise<unknown>)(...args);
              await runA();
              return r;
            },
          });
          await uploadAPI(await putRequest({ name, body: back, file: `${back}.csv` }), { ...uploadEnv(), BUCKET: bucket }, "c1", late);
        } else {
          const bucket = proxied({
            list: async (target, args) => {
              const listed = await target.list(args[0] as R2ListOptions);
              if (point === "list") await runB();
              return listed;
            },
            get: async (target, args) => {
              const got = await (target.get as (...a: unknown[]) => Promise<unknown>)(...args);
              if (point === "get" && args[0] === xKey) await runB();
              return got;
            },
            delete: async (target, args) => {
              if (point === "delete-before") await runB();
              const r = await target.delete(args[0] as string | string[]);
              if (point === "delete-after") await runB();
              return r;
            },
          });
          await uploadAPI(await putRequest({ name, body: "Z", file: "Z.csv" }), { ...uploadEnv(), BUCKET: bucket }, "c1", late);
        }
        expect(raced, "割り込みが起きた").toBe(true);
        const row = await env.DB.prepare("SELECT sha256 FROM reports WHERE id = ?1").bind(id).first<{ sha256: string }>();
        const head = await env.BUCKET.head(`${id}/${row?.sha256}`);
        expect(head, "D1 が指す中身が R2 に在る").not.toBeNull();
        // 掃除が置き直した中身も、ダウンロードのファイル名にする報告の名前と、D1 が指す上げの元のファイル名を持つ
        expect(head?.customMetadata?.name, "D1 が指す中身が報告の名前を持つ").toBe(name);
        const file = row?.sha256 === (await sha256Hex("Z")) ? "Z.csv" : `${back}.csv`;
        expect(head?.customMetadata, "D1 が指す中身が名前と元のファイル名を持つ").toEqual({ name, file });
      });
    }
  }

  it("D1 が指す中身が R2 に無ければ、同じ中身の上げ直しが置き直す（バージョンは上げない）", async () => {
    const id = await at("heal", "1", Date.now());
    const s1 = await sha256Hex("1");
    await env.BUCKET.delete(`${id}/${s1}`);
    const res = await uploadAPI(await putRequest({ name: "heal", body: "1" }), uploadEnv(), "c1");
    expect(await res.json()).toMatchObject({ version: 1, bumped: false });
    expect(await env.BUCKET.head(`${id}/${s1}`)).not.toBeNull();
  });

  it("中身は報告の名前を持ち、前のバージョンが名前なしで置いた中身は、同じ中身の出し直しで名前を持つ", async () => {
    const name = "名前 \"付き\".csv";
    const id = await at(name, "a,b", Date.now());
    const s = await sha256Hex("a,b");
    expect((await env.BUCKET.head(`${id}/${s}`))?.customMetadata?.name).toBe(name);
    // 前のバージョンの口が置いた形（custom metadata が無い）に戻し、同じ中身を出し直す
    await env.BUCKET.put(`${id}/${s}`, "a,b", { httpMetadata: { contentType: "text/markdown; charset=utf-8" } });
    expect((await env.BUCKET.head(`${id}/${s}`))?.customMetadata?.name).toBeUndefined();
    // 出し直しの Content-Type が違っても、D1 と揃った置いてある形式を残す
    const res = await uploadAPI(await putRequest({ name, body: "a,b", contentType: "text/csv" }), uploadEnv(), "c1");
    expect(await res.json()).toMatchObject({ version: 1, bumped: false });
    const head = await env.BUCKET.head(`${id}/${s}`);
    expect(head?.customMetadata?.name).toBe(name);
    expect(head?.httpMetadata?.contentType).toBe("text/markdown; charset=utf-8");
  });

  it("前の中身を消せなくても、上げは成り立つ", async () => {
    const broken = new Proxy(env.BUCKET, {
      get(target, prop) {
        if (prop === "list") return async () => Promise.reject(new Error("list が落ちた"));
        return Reflect.get(target, prop).bind(target);
      },
    });
    await uploadAPI(await putRequest({ name: "keep", body: "1" }), uploadEnv(), "c1");
    const res = await uploadAPI(await putRequest({ name: "keep", body: "2" }), { ...uploadEnv(), BUCKET: broken }, "c1", Date.now() + 2 * OLD_CONTENT_MS);
    expect(res.status).toBe(200);
    expect(((await res.json()) as { version: number }).version).toBe(2);
  });
});

// 元のファイル名（X-Tray-Filename）。application/octet-stream で上がる csv・zip も、ダウンロードの名前に拡張子が付く
describe("元のファイル名", () => {
  const stored = async (name: string) =>
    env.DB.prepare("SELECT id, sha256, version, file FROM reports WHERE cell = 'c1' AND name = ?1")
      .bind(name)
      .first<{ id: string; sha256: string; version: number; file: string }>();
  const download = async (name: string) => {
    const row = await stored(name);
    const res = await viewFace(new Request(await signedURL(VIEW_ORIGIN, `${row?.id}/${row?.sha256}`, SIGNING_KEY)), viewEnv());
    return res.headers.get("Content-Disposition");
  };

  for (const [file, body] of [["data.csv", "a,b\n1,2\n"], ["bundle.zip", "PK\u0003\u0004"]] as const) {
    it(`application/octet-stream で上がる ${file} のダウンロード名に拡張子が付く`, async () => {
      const name = `2026-12-06-${file.split(".")[0]}`;
      const res = await uploadAPI(await putRequest({ name, body, contentType: "application/octet-stream", file }), uploadEnv(), "c1");
      expect(res.status).toBe(200);
      const want = `${name}${file.slice(file.lastIndexOf("."))}`;
      expect(await download(name)).toBe(`attachment; filename="${want}"; filename*=UTF-8''${want}`);
    });
  }

  it("元のファイル名を送らない前のバージョンのセルの上げは今までどおり通り、拡張子を足さない", async () => {
    const name = "2026-12-06-data";
    const res = await uploadAPI(await putRequest({ name, body: "a,b", contentType: "application/octet-stream" }), uploadEnv(), "c1");
    expect(res.status).toBe(200);
    expect((await stored(name))?.file).toBe("");
    expect(await download(name)).toBe(`attachment; filename="${name}"; filename*=UTF-8''${name}`);
  });

  it("同じ中身の出し直しは、送られた元のファイル名に替え、送らないセルの出し直しでは残す（バージョンは上げない）", async () => {
    const name = "2026-12-06-again";
    const put = async (file?: string, body = "a,b") =>
      (await uploadAPI(await putRequest({ name, body, contentType: "application/octet-stream", file }), uploadEnv(), "c1")).json();
    await put("again.csv");
    expect(await put("again.tsv")).toMatchObject({ version: 1, bumped: false });
    expect((await stored(name))?.file).toBe("again.tsv");
    expect(await download(name)).toContain(`filename="${name}.tsv"`);
    expect(await put()).toMatchObject({ version: 1, bumped: false });
    expect((await stored(name))?.file).toBe("again.tsv");
    expect(await download(name)).toContain(`filename="${name}.tsv"`);
    // 送らないセルの新しい中身は、前の中身の元のファイル名を引き継がない
    expect(await put(undefined, "c,d")).toMatchObject({ version: 2, bumped: true });
    expect((await stored(name))?.file).toBe("");
    expect(await download(name)).toBe(`attachment; filename="${name}"; filename*=UTF-8''${name}`);
  });

  it("R2 に無い中身を同じ中身の出し直しが置き直すとき、送らないセルなら D1 の元のファイル名を持たせる", async () => {
    const name = "2026-12-06-heal";
    await uploadAPI(await putRequest({ name, body: "a,b", contentType: "application/octet-stream", file: "heal.csv" }), uploadEnv(), "c1");
    const row = await stored(name);
    await env.BUCKET.delete(`${row?.id}/${row?.sha256}`);
    await uploadAPI(await putRequest({ name, body: "a,b", contentType: "application/octet-stream" }), uploadEnv(), "c1");
    expect((await env.BUCKET.head(`${row?.id}/${row?.sha256}`))?.customMetadata).toEqual({ name, file: "heal.csv" });
  });

  // 重なりの順は R2 の put の直前に割り込んで決める。直す前は、割り込まれた側が D1 を読んだときの古い元のファイル名を
  // 最後に R2 へ書き、D1 と R2 がずれた
  // gone: 中身が R2 に無い（重なった掃除が消した）ところへ、2つの出し直しが重なる
  for (const gone of [false, true]) it(`同じ中身を別の元のファイル名で重ねて出し直しても、最後は D1 と R2 の元のファイル名が揃う${gone ? "（中身が R2 に無い）" : ""}`, async () => {
    const name = `2026-12-06-race-file${gone ? "-gone" : ""}`;
    const put = async (file: string, e = uploadEnv()) =>
      uploadAPI(await putRequest({ name, body: "a,b", contentType: "application/octet-stream", file }), e, "c1");
    await put("first.csv");
    if (gone) {
      const r = await stored(name);
      await env.BUCKET.delete(`${r?.id}/${r?.sha256}`);
    }
    let raced = false;
    const bucket = new Proxy(env.BUCKET, {
      get(target, prop) {
        if (prop === "put") {
          return async (...args: unknown[]) => {
            if (!raced) {
              raced = true;
              await put("b.zip");
            }
            return (target.put as (...a: unknown[]) => Promise<unknown>)(...args);
          };
        }
        return Reflect.get(target, prop).bind(target);
      },
    });
    await put("a.csv", { ...uploadEnv(), BUCKET: bucket });
    expect(raced, "割り込みが起きた").toBe(true);
    const row = await stored(name);
    const head = await env.BUCKET.head(`${row?.id}/${row?.sha256}`);
    expect(head?.customMetadata, "R2 の元のファイル名が D1 と同じ").toEqual({ name, file: row?.file });
    expect(row?.file).toBe("b.zip");
    expect(await download(name)).toContain(`filename="${name}.zip"`);
  });

  // 同じ新しい中身の上げ（バージョンを上げる）が2つ重なる。A が R2 に置いてから D1 を切り替えるまでの間に、B が別の元のファイル名で
  // 全部を済ませる。直す前は、A が切り替えたあと R2 に在るかだけを見て、D1 は A・R2 は B の元のファイル名のまま残った
  it("同じ新しい中身の上げが別の元のファイル名で重なっても、最後は D1 と R2 の元のファイル名が揃う", async () => {
    const name = "2026-12-06-race-bump";
    const put = async (file: string, e = uploadEnv()) =>
      uploadAPI(await putRequest({ name, body: "W", contentType: "application/octet-stream", file }), e, "c1");
    await uploadAPI(await putRequest({ name, body: "V", contentType: "application/octet-stream", file: "v.csv" }), uploadEnv(), "c1");
    let raced = false;
    const bucket = new Proxy(env.BUCKET, {
      get(target, prop) {
        if (prop === "put") {
          return async (...args: unknown[]) => {
            const r = await (target.put as (...a: unknown[]) => Promise<unknown>)(...args);
            if (!raced) {
              raced = true;
              await put("w2.tsv");
            }
            return r;
          };
        }
        return Reflect.get(target, prop).bind(target);
      },
    });
    await put("w.csv", { ...uploadEnv(), BUCKET: bucket });
    expect(raced, "割り込みが起きた").toBe(true);
    const row = await stored(name);
    expect(row?.sha256).toBe(await sha256Hex("W"));
    expect((await env.BUCKET.head(`${row?.id}/${row?.sha256}`))?.customMetadata, "R2 の元のファイル名が D1 と同じ").toEqual({ name, file: row?.file });
  });

  it("掃除が D1 を読んだあとに、同じ中身の出し直しが元のファイル名を替えても、最後は D1 と R2 が揃う", async () => {
    const name = "2026-12-06-race-drop";
    const t = Date.now();
    const late = t + 2 * OLD_CONTENT_MS;
    const put = async (body: string, file: string, now: number, e = uploadEnv()) =>
      uploadAPI(await putRequest({ name, body, contentType: "application/octet-stream", file }), e, "c1", now);
    await put("X", "X.csv", t);
    await put("Y", "Y.csv", t + 60_000);
    const id = (await stored(name))?.id;
    const xKey = `${id}/${await sha256Hex("X")}`;
    // 掃除が X を読んだ直後に X へ戻す上げ直し（D1 は X を指す）。掃除が X を消したあと、置き直す直前に同じ中身の出し直しが
    // 元のファイル名を替える
    let back = false;
    let deleted = false;
    let renamed = false;
    const call = (target: R2Bucket, prop: string, args: unknown[]) =>
      (Reflect.get(target, prop) as (...a: unknown[]) => Promise<unknown>).apply(target, args);
    const bucket = new Proxy(env.BUCKET, {
      get(target, prop) {
        if (prop === "get") {
          return async (...args: unknown[]) => {
            const r = await call(target, "get", args);
            if (args[0] === xKey && !back) {
              back = true;
              await put("X", "X.csv", late);
            }
            return r;
          };
        }
        if (prop === "delete") {
          return async (...args: unknown[]) => {
            const r = await call(target, "delete", args);
            if (args[0] === xKey) deleted = true;
            return r;
          };
        }
        if (prop === "put") {
          return async (...args: unknown[]) => {
            if (deleted && args[0] === xKey && !renamed) {
              renamed = true;
              await put("X", "X2.tsv", late);
            }
            return call(target, "put", args);
          };
        }
        return Reflect.get(target, prop).bind(target);
      },
    });
    await put("Z", "Z.csv", late, { ...uploadEnv(), BUCKET: bucket });
    expect([back, deleted, renamed], "割り込みが起きた").toEqual([true, true, true]);
    const row = await stored(name);
    expect([row?.sha256, row?.file]).toEqual([await sha256Hex("X"), "X2.tsv"]);
    expect((await env.BUCKET.head(xKey))?.customMetadata, "R2 の元のファイル名が D1 と同じ").toEqual({ name, file: "X2.tsv" });
  });

  const bad: [string, string][] = [
    ["空", ""],
    ["%2F を含む", "a%2Fb.csv"],
    ["制御文字", "a%0Ab.csv"],
    ["解けない符号化", "a%E3%81.csv"],
    ["200 バイトを超える", `${"%E3%81%82".repeat(67)}.c`],
  ];
  for (const [what, value] of bad) {
    it(`読めない元のファイル名（${what}）を断る`, async () => {
      const req = await putRequest({ name: "2026-12-06-bad", body: "x", contentType: "application/octet-stream" });
      req.headers.set("X-Tray-Filename", value);
      const res = await uploadAPI(req, uploadEnv(), "c1");
      expect(res.status).toBe(400);
      expect(((await res.json()) as { error: string }).error).toBe("filename");
      expect(await stored("2026-12-06-bad")).toBeNull();
    });
  }
});

describe("名前とヘッダ", () => {
  const key = "tray_names000000000000";
  const bad: [string, string][] = [
    ["%2F で段をまたぐ名前", "a%2Fb"],
    ["制御文字", "a%0Ab"],
    ["解けない符号化", "a%E3%81"],
    ["200 バイトを超える名前", "%E3%81%82".repeat(67)],
  ];
  for (const [what, seg] of bad) {
    it(`${what}を断る`, async () => {
      await putKey("c1", key);
      const req = await putRequest({ name: "ok", body: "x", key });
      const res = await send(new Request(`${UPLOAD_ORIGIN}/v1/reports/andon/${seg}`, req));
      expect(res.status).toBe(400);
    });
  }

  it("200 バイトちょうどの UTF-8 の名前は受ける", async () => {
    await putKey("c1", key);
    const name = `${"あ".repeat(66)}xy`;
    expect(new TextEncoder().encode(name).length).toBe(200);
    expect((await send(await putRequest({ name, body: "x", key }))).status).toBe(200);
  });

  it("プロジェクトの無い報告は - で受ける", async () => {
    await putKey("c1", key);
    expect((await send(await putRequest({ project: "-", name: "n", body: "x", key }))).status).toBe(200);
    expect(await rows("-")).toHaveLength(1);
  });

  it("本文と合わない sha256 と、知らない種類を断る", async () => {
    await putKey("c1", key);
    const req = await putRequest({ name: "s", body: "x", key });
    req.headers.set("X-Tray-Sha256", "0".repeat(64));
    expect((await send(req)).status).toBe(400);
    expect((await send(await putRequest({ name: "k", body: "x", key, kind: "other" }))).status).toBe(400);
    expect(await rows()).toHaveLength(0);
  });

  it("20 MiB を超える本文を断る", async () => {
    await putKey("c1", key);
    const big = "a".repeat(20 * 1024 * 1024 + 1);
    expect((await send(await putRequest({ name: "big", body: big, key }))).status).toBe(413);
  });

  it("GET /v1/meta は鍵なしでバージョンを返す", async () => {
    const res = await send(new Request(`${UPLOAD_ORIGIN}/v1/meta`));
    expect(res.status).toBe(200);
    expect(typeof res.body.version).toBe("string");
  });
});

describe("枚数（andon tray status）", () => {
  const key = "tray_stats000000000000";
  it("GET /v1/stats はそのセルの直近の日数に上げた回数と開いた報告の数だけを返す", async () => {
    await putKey("c1", key);
    await putKey("c2", "tray_otherkey000000000");
    const now = Date.now();
    for (const body of ["v1", "v2"]) expect((await send(await putRequest({ name: "a", body, key }))).status).toBe(200);
    expect((await send(await putRequest({ name: "b", body: "x", key }))).status).toBe(200);
    expect((await send(await putRequest({ name: "c", body: "x", key: "tray_otherkey000000000" }))).status).toBe(200);
    const ids = (await env.DB.prepare("SELECT id, cell FROM reports ORDER BY name").all<{ id: string; cell: string }>()).results;
    // a を2度、c（ほかのセル）を1度開き、8日前に上げて開いた古い記録を1つ置く
    for (const r of [ids[0], ids[0], ids[2]])
      await env.DB.prepare("INSERT INTO opens (report_id, version, at) VALUES (?1, 1, ?2)").bind(r?.id, now).run();
    await env.DB.prepare("INSERT INTO uploads (report_id, version, at) VALUES (?1, 9, ?2)").bind(ids[1]?.id, now - 8 * 86400000).run();
    await env.DB.prepare("INSERT INTO opens (report_id, version, at) VALUES (?1, 9, ?2)").bind(ids[1]?.id, now - 8 * 86400000).run();
    const stats = (days?: string) =>
      send(new Request(`${UPLOAD_ORIGIN}/v1/stats${days ? `?days=${days}` : ""}`, { headers: { Authorization: `Bearer ${key}` } }));
    expect(await stats()).toEqual({ status: 200, body: { days: 7, uploaded: 3, opened: 1 } });
    expect(await stats("9")).toEqual({ status: 200, body: { days: 9, uploaded: 4, opened: 2 } });
    for (const bad of ["0", "91", "x", "7.5"]) expect((await stats(bad)).status).toBe(400);
    // 鍵の無い要求は断る（ほかのセルの数を見せない）
    expect((await send(new Request(`${UPLOAD_ORIGIN}/v1/stats`))).status).toBe(401);
  });
});

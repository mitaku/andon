#!/usr/bin/env node
// イメージの tray の確かめ（ADR-0064 決めたこと 6・26・28）。job tray の中でだけ回す（tests/ のシェルにしない）。
// 1. image/Dockerfile の段 tray を命令の順に解き、一時の置き場で同じように組む（COPY は tray/ から写し、RUN は sh で打つ。
//    写す先の /out/tray は一時の置き場の out に替えて、写す手 mkdir と cp もその位置で打つ）。
// 2. image/apply-main.sh が tray を組む打ち方が、段 tray の RUN の打ち方と同じ並びかを、写す手の位置と写すものも含めて比べる
//    （写す先は段の /out/tray と当てる道具の "$build/pkg/tray" を同じ <先> と読む）。
// 3. 写した先の node_modules（イメージの /opt/andon/tray/node_modules に当たる）に組み立ての道具（devDependencies と、
//    vite.config.ts が読む package と、package.json の scripts が打つ command の持ち主の package）が入れ子も含めて無く、
//    本番の依存（dependencies）が全部あること。道具が入っていれば
//    見つけられることを、最初の RUN（全部の依存を入れる）のあとに先に確かめる。
// 4. 写した先で scripts/serve.mjs が起動し、一覧の面が画面の HTML と、その HTML が読む JS を返すこと。
// 終了コード 0 で全部通った。

import { spawn, spawnSync } from "node:child_process";
import { once } from "node:events";
import { cpSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, realpathSync, rmSync } from "node:fs";
import { request } from "node:http";
import { tmpdir } from "node:os";
import { basename, dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const repo = resolve(root, "..");
const dir = mkdtempSync(join(tmpdir(), "tray-image-check-"));
const work = join(dir, "src");
const out = join(dir, "out");
let failed = 0;

function check(ok, what) {
  console.log(`${ok ? "ok  " : "FAIL"} ${what}`);
  if (!ok) failed++;
  return ok;
}

// 行の続き（行末の \）をつなぐ
const joinLines = (text) => text.replace(/\\\n/g, " ").split("\n");
// && でつないだ打ち方を1つずつに分け、空白を詰める
const splitCommands = (s) =>
  s
    .split("&&")
    .map((c) => c.trim().replace(/\s+/g, " "))
    .filter((c) => c !== "");
// 写す先（段の /out/tray と当てる道具の "$build/pkg/tray"）を同じ <先> と読む
const DEST = "<先>";
const stageDest = (c) => c.replace(/(^|\s)\/out\/tray(\/?)(?=\s|$)/g, `$1${DEST}$2`);
const applyDest = (c) => c.replace(/"\$build\/pkg\/tray(\/?)"/g, `${DEST}$1`);

// 段 tray の命令（FROM … AS tray の次の行から、次の FROM の前まで）
function trayStage(dockerfile) {
  const lines = joinLines(dockerfile);
  const start = lines.findIndex((l) => /^FROM \S+ AS tray\s*$/.test(l));
  if (start < 0) return null;
  const out = [];
  for (const l of lines.slice(start + 1)) {
    if (/^FROM /.test(l)) break;
    const t = l.trim();
    if (t === "" || t.startsWith("#")) continue;
    out.push(t);
  }
  return out;
}

// 段 tray の RUN の打ち方の並び（写す先は <先>）
function stageCommands(stage) {
  return stage
    .filter((l) => /^RUN /.test(l))
    .flatMap((l) => splitCommands(l.slice(4)))
    .map(stageDest);
}

// image/apply-main.sh が tray を組む打ち方（cd "$build/src/tray" から || die の前まで）の並び。"$bun" は bun と読む
function applyCommands(script) {
  const lines = joinLines(script);
  const i = lines.findIndex((l) => l.includes('(cd "$build/src/tray"'));
  if (i < 0) return null;
  const body = lines[i].replace(/^.*\(cd "\$build\/src\/tray"/, "").replace(/\)\s*\|\|\s*die .*$/, "");
  return splitCommands(body).map((c) => applyDest(c.replace(/\s*>&2$/, "").replace(/^"\$bun" /, "bun ").trim()));
}

const same = (a, b) => a.length === b.length && a.every((x, i) => x === b[i]);

// node_modules の中の、名前が tools のどれかの package の置き場（入れ子の node_modules も見る）
function toolsIn(nodeModules, tools) {
  const found = [];
  const walk = (d) => {
    let ents;
    try {
      ents = readdirSync(d, { withFileTypes: true });
    } catch {
      return;
    }
    for (const e of ents) {
      if (!e.isDirectory() || e.name === ".bin" || e.name === ".cache") continue;
      const scoped = e.name.startsWith("@");
      const pkgs = scoped
        ? readdirSync(join(d, e.name), { withFileTypes: true })
            .filter((x) => x.isDirectory())
            .map((x) => `${e.name}/${x.name}`)
        : [e.name];
      for (const p of pkgs) {
        if (tools.has(p)) found.push(join(d, p));
        const inner = join(d, p, "node_modules");
        if (existsSync(inner)) walk(inner);
      }
    }
  };
  walk(nodeModules);
  return found;
}

// vite.config.ts が読む package（相対でない import の名前。@scope/name か name）
function configImports(text) {
  const names = new Set();
  for (const m of text.matchAll(/^\s*import\s[^;]*?from\s+["']([^"'.][^"']*)["']/gm)) {
    const parts = m[1].split("/");
    names.add(m[1].startsWith("@") ? parts.slice(0, 2).join("/") : parts[0]);
  }
  return names;
}

// package.json の scripts が && でつないで打つ command のうち、node_modules/.bin にあるものの持ち主の package
// （全部の依存を入れたあとに読む。dependencies に置き直した組み立てや検査の道具も、打たれる名前から拾う）
function scriptTools(scripts, nodeModules) {
  const names = new Set();
  for (const cmd of Object.values(scripts ?? {})) {
    for (const seg of cmd.split("&&")) {
      const bin = seg.trim().split(/\s+/)[0];
      if (!bin || bin === "node" || bin === "bun") continue;
      let real;
      try {
        real = realpathSync(join(nodeModules, ".bin", bin));
      } catch {
        continue;
      }
      const parts = relative(nodeModules, real).split("/");
      if (parts[0] === "..") continue;
      names.add(parts[0].startsWith("@") ? parts.slice(0, 2).join("/") : parts[0]);
    }
  }
  return names;
}

function get(port, host, path) {
  return new Promise((ok, ng) => {
    const r = request({ host: "127.0.0.1", port, path, headers: { host } }, (res) => {
      let body = "";
      res.setEncoding("utf8");
      res.on("data", (c) => (body += c));
      res.on("end", () => ok({ status: res.statusCode, type: res.headers["content-type"] ?? "", body }));
    });
    r.on("error", ng);
    r.end();
  });
}

async function serveCheck(built) {
  const proc = spawn(process.execPath, [join(built, "scripts/serve.mjs"), "--cell", "check", "--data", join(dir, "data")], {
    cwd: built,
    stdio: ["ignore", "pipe", "inherit"],
  });
  try {
    const line = await new Promise((ok, ng) => {
      let buf = "";
      const t = setTimeout(() => ng(new Error("serve.mjs が 60 秒のうちに動き始めない")), 60_000);
      proc.stdout.on("data", (c) => {
        buf += c;
        const n = buf.indexOf("\n");
        if (n >= 0) {
          clearTimeout(t);
          ok(buf.slice(0, n));
        }
      });
      proc.on("exit", (code) => ng(new Error(`serve.mjs が止まった（終了コード ${code}）`)));
    });
    const port = Number(new URL(JSON.parse(line).list).port);
    const host = "tray.check.localhost";
    const page = await get(port, host, "/");
    check(page.status === 200 && page.body.includes('<html lang="ja">'), `一覧の面が画面の HTML を返す（${page.status}）`);
    const js = page.body.match(/src="(\/assets\/[^"]+\.js)"/)?.[1];
    if (check(js !== undefined, `画面の HTML が JS を読む（${js}）`)) {
      const s = await get(port, host, js);
      check(s.status === 200 && /javascript/.test(s.type), `画面の JS を返す（${s.status} ${s.type}）`);
    }
  } finally {
    if (proc.exitCode === null) {
      const exited = once(proc, "exit");
      proc.kill("SIGTERM");
      await Promise.race([exited, new Promise((ok) => setTimeout(ok, 10_000))]);
    }
  }
}

async function main() {
  // 1・2. 段 tray と当てる道具の打ち方を読む
  const stage = trayStage(readFileSync(join(repo, "image/Dockerfile"), "utf8"));
  const apply = applyCommands(readFileSync(join(repo, "image/apply-main.sh"), "utf8"));
  if (!check(stage !== null && apply !== null, "image/Dockerfile の段 tray と image/apply-main.sh の tray の組み方を読めた")) return;
  const want = stageCommands(stage);
  const installs = want.filter((c) => /^bun install /.test(c));
  // 比べる元を読めたこと: 全部の依存を入れる install が先、本番だけの install が後
  check(
    installs.length === 2 && !installs[0].includes("--production") && installs[1].includes("--production"),
    `段 tray は全部の依存を入れてから、本番の依存だけを入れ直す: ${want.join(" | ")}`,
  );
  // 写す手（cp）は本番の依存を入れ直した後で、node_modules を写す
  const cp = want.findIndex((c) => /^cp -R /.test(c));
  check(
    cp > want.lastIndexOf(installs[1]) && want[cp].split(" ").includes("node_modules") && want[cp].endsWith(` ${DEST}/`),
    `段 tray は本番の依存を入れ直した後で、node_modules を写す: ${want[cp]}`,
  );
  check(same(want, apply), `image/apply-main.sh は段 tray と同じ打ち方・順で組む: ${apply.join(" | ")}`);
  check(!same(want, [...apply.slice(1), apply[0]]), "打ち方の比べは、順の違う並びを違うと見る（比べが見ている）");

  // 1. 段 tray の命令を順に打つ
  const pkg = JSON.parse(readFileSync(join(root, "package.json"), "utf8"));
  const tools = new Set([...Object.keys(pkg.devDependencies ?? {}), ...configImports(readFileSync(join(root, "vite.config.ts"), "utf8"))]);
  const prod = Object.keys(pkg.dependencies ?? {});
  check(tools.has("vite") && tools.has("@solidjs/vite-plugin") && tools.has("@stylexjs/unplugin") && prod.includes("miniflare"),
    `組み立ての道具と本番の依存を読めた（道具 ${[...tools].join(" ")}）`);
  // .dockerignore と同じく、tray の直下のこれらは写さない
  const skip = new Set(["node_modules", "dist", "test-results", "playwright-report"]);
  mkdirSync(work, { recursive: true });
  let runs = 0;
  for (const l of stage) {
    const [op, ...rest] = l.split(" ");
    const args = rest.join(" ");
    if (op === "WORKDIR") continue;
    if (op === "COPY") {
      const srcs = rest.slice(0, -1);
      if (rest.at(-1) !== "./" || !srcs.every((s) => s.startsWith("tray/"))) {
        check(false, `段 tray の COPY を解けない: ${l}`);
        return;
      }
      for (const s of srcs) {
        const from = join(repo, s);
        const to = s === "tray/" ? work : join(work, basename(s));
        cpSync(from, to, { recursive: true, filter: (p) => !skip.has(relative(join(repo, "tray"), p)) });
      }
      continue;
    }
    if (op !== "RUN") {
      check(false, `段 tray の命令を解けない: ${l}`);
      return;
    }
    for (const c of splitCommands(args).map(stageDest)) {
      const r = spawnSync("sh", ["-c", c.replaceAll(DEST, `'${out}'`)], { cwd: work, stdio: "inherit" });
      if (!check(r.status === 0, `段 tray の打ち方 ${c}`)) return;
    }
    runs++;
    if (runs === 1) {
      const fromScripts = scriptTools(pkg.scripts, join(work, "node_modules"));
      check(
        fromScripts.has("vite") && fromScripts.has("typescript") && fromScripts.has("vitest"),
        `scripts が打つ command の持ち主を読めた（${[...fromScripts].join(" ")}）`,
      );
      for (const t of fromScripts) tools.add(t);
      // 道具が入っていれば見つけられること（全部の依存を入れたあと）
      check(toolsIn(join(work, "node_modules"), tools).length > 0, "全部の依存を入れたあとは、組み立ての道具を見つける（確かめが見ている）");
    }
  }

  // 3. 写した先の node_modules（イメージの /opt/andon/tray/node_modules に当たる）
  const shipped = join(out, "node_modules");
  if (!check(existsSync(shipped), "写した先に node_modules がある")) return;
  const left = toolsIn(shipped, tools);
  check(left.length === 0, `写した先の node_modules に組み立ての道具が無い${left.length ? `: ${left.map((p) => relative(out, p)).join(" ")}` : ""}`);
  const miss = prod.filter((p) => !existsSync(join(shipped, p)));
  check(miss.length === 0, `写した先の node_modules に本番の依存が全部ある${miss.length ? `（無い: ${miss.join(" ")}）` : ""}`);
  const du = spawnSync("du", ["-sm", shipped], { encoding: "utf8" });
  console.log(`     node_modules: ${du.stdout.split("\t")[0]} MB`);

  // 4. 写した先で serve.mjs が画面を返す
  await serveCheck(out);
}

try {
  await main();
} catch (e) {
  check(false, String(e?.message ?? e));
} finally {
  rmSync(dir, { recursive: true, force: true });
}
console.log(failed === 0 ? "all ok" : `${failed} 件失敗`);
process.exit(failed === 0 ? 0 : 1);

// A lazy file browser for the focused pane's folder, with bounded read-only previews.
//
// files-plus: a changed copy of Herdr's shipped `files` mod (herdr-app 0.1.21, defaults/mods/files),
// by the herdr-app authors, under the Apache License 2.0 (LICENSE beside this file).
// Changed by herdr-flightdeck: images (png, jpg, gif, webp, bmp, svg) preview as pictures, and
// Mermaid files (.mmd, .mermaid) as diagrams drawn by Pele (pele/, MIT), and Markdown rendered,
// with its Mermaid blocks and image lines drawn, and HTML read as text with a button to open it in
// the browser, on this computer and on other machines.
// Changed by Andon: the quoting of PowerShell arguments in files-plus's own programs (psQuote);
// what files-plus reads by itself refuses symbolic links (unlinked); and its own programs follow
// directory()'s choice of sh or PowerShell, so pictures and diagrams show on a remote Windows
// machine and with the terminals in WSL too (own); what files-plus reads or copies by itself is a
// regular file (no FIFO or device), and an empty one or a failed copy leaves nothing in the cache;
// and the system's opener (explorer.exe, open, xdg-open) that doesn't start or fails shows why in the
// panel (openWith).
// Everything else is Herdr's code as shipped.
import { View, div, svg, image } from "gpui-kit";
import { v_flex, h_flex, Editor, EditorState, TextView } from "gpui-base";
import { spaces, panes, focused, exec, readTextFile, watchFolder, theme, settings, window, props, appHome } from "herdr";
import * as fs from "fs/promises";
import { render as renderMermaid } from "./pele/pele.js";

// The panels share data in one VM, but their host tasks belong to separate copies.
const scans = globalThis[Symbol.for("herdr.repoStatus.v2")] ??= new Map();

async function repoStatus(root, on, { after, visiting, urgent, allowInactive }, cx, current) {
  const repo = JSON.stringify([on, root]), now = Date.now();
  for (const [key, scan] of scans) {
    if (scan.pollAt <= now || (!scan.pollAt && scan.task.is_done())) scans.delete(key);
  }
  while (current()) {
    let scan = scans.get(repo);
    const pending = scan && !scan.pollAt && !scan.task.is_done();
    const reusable = scan?.status?.code === 0 && Date.now() < scan.pollAt
      && (scan.started >= after || (!urgent && Date.now() < scan.watchAt));
    if (!reusable && (!pending || (visiting && scan.started !== undefined && scan.started < after))) {
      if (!allowInactive && window()?.active === false) return null;
      const next = {};
      next.task = cx.spawn(async cx => {
        await cx.sleep(25); // Let both listeners for a watch batch join before starting Git.
        if (!allowInactive && window()?.active === false) return;
        next.started = Date.now();
        try {
          next.status = await exec("git", ["--no-optional-locks", "-c", "core.fsmonitor=false", "status", "--porcelain=v1", "-z", "--no-renames", "--untracked-files=all"], { cwd: root, on });
        } catch (error) {
          next.error = error;
        } finally {
          const finished = Date.now(), duration = finished - next.started;
          const delay = duration < 500 ? 0 : Math.min(60000, 5 * duration);
          next.watchAt = finished + delay;
          next.pollAt = finished + Math.max(10000, delay);
          if (next.status?.code !== 0 && scans.get(repo) === next) scans.delete(repo);
        }
      });
      scans.set(repo, next);
      scan = next;
    }
    // Resume through our own host task, so another copy's close cannot cancel our follow-up work.
    while (current() && !scan.pollAt && !scan.task.is_done()) await cx.sleep(50);
    if (!current()) return null;
    if (!scan.pollAt) continue; // The scanning copy closed or reloaded.
    return scan;
  }
  return null;
}

function location() {
  const space = spaces().find(s => s.active), f = focused();
  const pane = f?.pane ? panes().find(p => p.pane === f.pane) : null;
  const on = f?.pane === null ? (f.terminal?.includes("/") ? f.terminal.split("/")[0] : null) : space?.machine ?? null;
  return { cwd: pane?.cwd || f?.cwd || space?.folder, on, space: space?.id };
}
const key = () => JSON.stringify(location());
const under = (root, path) => `${root.endsWith("/") ? root : root + "/"}${path}`;
const LANG = { ts: "js", tsx: "js", mts: "js", cts: "js", jsx: "js", mjs: "js", toml: "yaml", jsonc: "json", svelte: "html", vue: "html" };
const PER_FOLDER = 500, TOTAL = 5000;


// files-plus: image previews. image() draws only files under the app home, so a picture is
// copied into cache/files-plus/ first. fs.writeFile writes an empty file for bytes (herdr-app
// 0.1.10), so programs move the bytes: PowerShell copies a file here; from another machine,
// base64 travels as text and is decoded here.
const IMAGES = new Set(["png", "jpg", "jpeg", "gif", "webp", "bmp", "svg"]);
const MAX_IMAGE = 5 * 1024 * 1024; // base64 of it must fit exec's 8 MiB output
const CACHE = "cache/files-plus", KEEP = 50, KEEP_MS = 7 * 86400000;
const isImage = (path) => IMAGES.has((path.split(".").pop() ?? "").toLowerCase());
const mib = (n) => `${(n / 1048576).toFixed(1)} MiB`;
const windows = () => window()?.platform === "windows";
// A fixed script with quoted paths, as directory() below does.
// A PowerShell single-quoted string. PowerShell also ends one at ‘ ’ ‚ ‛, so each is doubled too
// (changed by Andon: a file name holding one could otherwise run as code).
const psQuote = (a) => `'${a.replace(/['\u2018\u2019\u201A\u201B]/g, (m) => m + m)}'`;
const ps = (on, script, ...args) =>
  exec("powershell", ["-NoProfile", "-NonInteractive", "-Command", `& { ${script} } ${args.map(psQuote).join(" ")}`], { on });
// Changed by Andon: files-plus's own programs run as directory() below chooses: PowerShell here on
// Windows unless the terminals run in WSL (exec then runs in the distribution, which has sh, and
// PowerShell isn't there), and on another machine that has no sh (a remote Windows); sh elsewhere.
const psHere = () => windows() && !settings()?.wsl;
async function own(on, script, psScript, ...args) {
  if (!on && psHere()) return ps(null, psScript, ...args);
  try { return await exec("sh", ["-c", script, "files-plus", ...args], { on }); }
  catch (e) {
    if (on && String(e).includes("cannot start sh: program not found")) return ps(on, psScript, ...args);
    throw e;
  }
}

// Changed by Andon: what files-plus reads by itself (pictures, diagrams, a page to open, the
// pictures a Markdown file names) is refused when the file, or any folder between the panel's folder
// and it, is a symbolic link (a reparse point on Windows), on the machine the file is on. A repository
// can hold a link to a file outside it. The check and the read are one program and one opened file, so
// a link put in the place between them isn't followed.
const MAX_MERMAID = 1024 * 1024;
const LINKED = "is or goes through a symbolic link: not read";
// Only a regular file is read (sh's test -f, as Herdr's own remote reads do; a FileInfo in PowerShell):
// a FIFO would hold the read until exec gives up.
const NOT_REGULAR = "Not a regular file: not read";
const CHANGED = "Changed while it was opened: not read";
// $1 is the panel's folder, the rest the folders and the file under it. Each folder is entered and the file
// opened as fd 3, then compared with what its name was just before (device and inode, a link not followed):
// a link entered or opened instead has another inode, and so has a file saved over at that moment. `read`
// then reads fd 3. `at` and `fd` print device and inode with GNU's stat, or macOS's when -c isn't there.
export const openSh = (read) => `no() { echo "$1" >&2; exit 1; }; link='${LINKED}'; other='${NOT_REGULAR}'; changed='${CHANGED}'; ` +
  'if stat -c %d . >/dev/null 2>&1; then at() { stat -c %d:%i -- "$1"; }; fd() { stat -L -c %d:%i /dev/fd/3; }; ' +
  'else at() { stat -f %d:%i -- "$1"; }; fd() { stat -f %d:%i <&3; }; fi; ' +
  'cd -- "$1" || exit 1; shift; while [ $# -gt 1 ]; do [ ! -L "./$1" ] || no "$link"; i=$(at "./$1") || exit 1; ' +
  'cd -- "./$1" || exit 1; [ "$(at .)" = "$i" ] || no "$changed"; shift; done; ' +
  '[ ! -L "./$1" ] || no "$link"; i=$(at "./$1") || exit 1; [ -f "./$1" ] || no "$other"; exec 3<"./$1" || exit 1; ' +
  `[ "$(fd)" = "$i" ] || no "$changed"; [ -f /dev/fd/3 ] || no "$other"; ${read}`;
// The same in PowerShell, as far as it goes without calling Windows itself: the links are looked for before
// the file is opened and again while it is held open ($f), when Windows lets nobody rename or delete it.
// -Force finds hidden files. `params` are the arguments before the folder; `read` reads $f ($i is its item).
const openPs = (read, params = "") => `param(${params}$r) $ErrorActionPreference = 'Stop'; $parts = $args; ` +
  "$look = { $p = $r; foreach ($s in $parts) { $p = Join-Path $p $s; $i = Get-Item -LiteralPath $p -Force -ErrorAction Stop; " +
  `if ($i.Attributes -band [IO.FileAttributes]::ReparsePoint) { [Console]::Error.WriteLine('${LINKED}'); exit 1 } }; ` +
  `if ($i -isnot [IO.FileInfo]) { [Console]::Error.WriteLine('${NOT_REGULAR}'); exit 1 }; $i }; ` +
  `$i = & $look; $f = [IO.File]::Open($i.FullName, 'Open', 'Read', 'ReadWrite'); try { $i = & $look; ${read} } finally { $f.Close() }`;
// The parts of a tree path, none of them "..".
function partsOf(path) {
  const parts = path.split("/").filter((x) => x && x !== ".");
  if (!parts.length || parts.includes("..")) throw new Error(`${path} is outside this folder`);
  return parts;
}
// What `sh` (or `psScript`) prints of the opened file.
async function readOpened(root, path, on, sh, psScript) {
  const r = await own(on, openSh(sh), openPs(psScript), root, ...partsOf(path));
  const said = r.stderr.trim();
  if (r.code !== 0) throw new Error(said === LINKED ? `${path} ${LINKED}` : said || "Cannot read this file");
  return r.stdout;
}
// The full path of a file to hand to the browser, once no part of it is a symbolic link. The browser opens
// it by its path, so only this one can't hold the file open from the check to the read.
async function unlinked(root, path, on) {
  if ((await readOpened(root, path, on, "echo ok", "'ok'")).trim() !== "ok") throw new Error("Cannot read this file");
  return under(root, partsOf(path).join("/"));
}

// FNV-1a: where, which file, its size and time name the cache file, so an edited picture is fetched again.
function fnv(text) {
  let h = 0x811c9dc5;
  for (let i = 0; i < text.length; i++) h = Math.imul(h ^ text.charCodeAt(i), 0x01000193) >>> 0;
  return h.toString(16).padStart(8, "0");
}

// files-plus: Mermaid. Pele draws SVG text in the mod; Herdr's SVG drawing ignores CSS variables,
// so Pele's are resolved to the theme's colors before the file is written (text writes fine).
const MERMAID = new Set(["mmd", "mermaid"]);
const isMermaid = (path) => MERMAID.has((path.split(".").pop() ?? "").toLowerCase());

function inlineColors(svgText, t) {
  const colors = { "--pele-bg": t.background, "--pele-fg": t.foreground, "--pele-muted": t.muted, "--pele-line": t.foreground,
    "--pele-surface": t.surface, "--pele-surface-alt": t.raised, "--pele-border": t.border, "--pele-accent": t.accent, "--pele-font": "sans-serif" };
  const declared = {};
  for (const [, name, value] of svgText.matchAll(/(--[\w-]+):([^;"]+)/g)) declared[name] = value;
  const resolve = (text, depth = 0) => depth > 5 ? text
    : text.replace(/var\((--[\w-]+)(?:,([^()]*))?\)/g, (_m, name, fallback) => colors[name] ?? (declared[name] ? resolve(declared[name], depth + 1) : fallback ?? ""));
  return resolve(svgText).replace(/--[\w-]+:[^;"]+;?/g, "");
}

// Draws the diagram into the cache at most `room` px wide: image() draws an SVG at the size its
// root says, so the size is written into the file (the viewBox keeps the drawing whole).
// Named by its text, the theme and the width, so an edit, a new theme or a resize draws it again.
async function cacheMermaid(root, path, on, room) {
  const { size } = await fileInfo(root, path, on);
  if (size > MAX_MERMAID) throw new Error(`Too large to draw (${mib(size)})`);
  const text = await readOpened(root, path, on, "cat <&3",
    "[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false); [Console]::Out.Write([IO.StreamReader]::new($f, [Text.Encoding]::UTF8).ReadToEnd())");
  // It can have grown since its size was read, and exec cuts what it prints at 8 MiB.
  if (text.length > MAX_MERMAID) throw new Error(`Too large to draw (${mib(text.length)})`);
  return drawMermaid(text, room);
}

async function drawMermaid(text, room) {
  const t = theme();
  const { svg: drawn, width, height } = renderMermaid(text);
  const scale = Math.min(1, room / width), w = Math.round(width * scale), h = Math.round(height * scale);
  const hash = fnv(`${text}\0${JSON.stringify(t)}\0${w}`);
  const dir = `${appHome()}/${CACHE}`;
  await fs.mkdir(dir, { recursive: true });
  const hit = (await fs.readdir(dir)).find((n) => n.endsWith(`-${hash}.svg`));
  const name = hit ?? `${Date.now()}-${hash}.svg`;
  if (!hit) await fs.writeFile(`${dir}/${name}`, inlineColors(drawn, t).replace(/ width="[\d.]+" height="[\d.]+"/, ` width="${w}" height="${h}"`));
  return { path: `${CACHE}/${name}`, width: w, height: h, room };
}

// files-plus: Markdown. TextView draws Markdown but no images, so the text is cut into blocks:
// Markdown for TextView, ```mermaid fences for Pele, and lines that are only an image for image().
const MARKDOWN = new Set(["md", "markdown"]);
const isMarkdown = (path) => MARKDOWN.has((path.split(".").pop() ?? "").toLowerCase());
// files-plus: HTML. TextView draws HTML without CSS, so the page is read as text here (its head,
// styles and scripts dropped), and "Open in browser" shows it as made: the file itself on this
// computer, a copy in the cache from another machine (files beside it don't come along).
const HTML = new Set(["html", "htm"]);
const isHtml = (path) => HTML.has((path.split(".").pop() ?? "").toLowerCase());
const MAX_HTML = 400000;
const htmlBody = (text) => text.replace(/<!--[\s\S]*?-->/g, "").replace(/<(head|script|style|template|noscript)\b[\s\S]*?<\/\1\s*>/gi, "");
const IMAGE_LINE = /^\s*!\[[^\]]*\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)\s*$/;

function markdownBlocks(text) {
  /** @type {{ kind: string, text?: string, src?: string, diagram?: { path: string, width: number, height: number }, picture?: string, error?: string }[]} */
  const blocks = [];
  const lines = text.replace(/\r\n/g, "\n").split("\n");
  let md = [], fence = null, mermaid = null;
  const flush = () => { if (md.join("").trim()) blocks.push({ kind: "md", text: md.join("\n") }); md = []; };
  for (const line of lines) {
    if (mermaid) {
      if (/^\s*(```|~~~)\s*$/.test(line)) { blocks.push({ kind: "mermaid", text: mermaid.join("\n") }); mermaid = null; }
      else mermaid.push(line);
      continue;
    }
    const open = line.match(/^\s*(```|~~~)\s*(\S*)/);
    if (fence) { md.push(line); if (open && line.trim().startsWith(fence)) fence = null; continue; }
    if (open && open[2].toLowerCase() === "mermaid") { flush(); mermaid = []; continue; }
    if (open) { fence = open[1]; md.push(line); continue; }
    const pic = !fence && line.match(IMAGE_LINE);
    if (pic && !/^[a-z]+:/i.test(pic[1])) { flush(); blocks.push({ kind: "image", src: decodeURI(pic[1]) }); continue; }
    md.push(line);
  }
  if (mermaid) blocks.push({ kind: "mermaid", text: mermaid.join("\n") });
  flush();
  return blocks;
}

// A link or image path relative to a file in the tree, as a tree path ("docs/a.md"); null if it leaves the tree.
function relative(from, target) {
  const parts = from.split("/").slice(0, -1);
  for (const p of target.replace(/\\/g, "/").split("/")) {
    if (p === "..") { if (!parts.length) return null; parts.pop(); }
    else if (p && p !== ".") parts.push(p);
  }
  return parts.join("/");
}

// Changed by Andon: the system's opener, checked. With the terminals in WSL, explorer.exe runs through
// WSL's interop, which can be off or broken: a program that doesn't start or that fails rejects with
// the reason, for the panel to show. explorer.exe exits 1 even when it opened the file, so 1 with
// nothing on stderr is taken as opened.
async function openWith(target) {
  const platform = window()?.platform;
  const program = platform === "windows" ? "explorer.exe" : platform === "macos" ? "open" : "xdg-open";
  let r;
  try { r = await exec(program, [target]); }
  catch (e) { throw new Error(`Cannot start ${program}: ${e instanceof Error ? e.message : String(e)}`); }
  const said = String(r?.stderr ?? "").trim();
  if (r?.code === 0 || (program === "explorer.exe" && r?.code === 1 && !said)) return;
  throw new Error(said.split("\n").slice(0, 4).join("\n") || `${program} failed (exit ${r?.code ?? "unknown"})`);
}

// Web links open in the person's browser. Only http(s): anything else could name a program.
async function openWeb(url) {
  if (!/^https?:\/\/[^\s]+$/i.test(url)) return;
  await openWith(url);
}

// Changed by Andon: GNU's stat, or macOS's when -c isn't there (as in openSh).
const INFO_SH = 'if stat -c %d . >/dev/null 2>&1; then stat -L -c "%s %Y" /dev/fd/3; else stat -f "%z %m" <&3; fi';
async function fileInfo(root, path, on) {
  const said = await readOpened(root, path, on, INFO_SH, "'{0} {1}' -f $f.Length, $i.LastWriteTimeUtc.Ticks");
  const [size, time] = said.trim().split(/\s+/).map(Number);
  if (!Number.isFinite(size) || !Number.isFinite(time)) throw new Error("Cannot read this file");
  return { size, time };
}

// Changed by Andon: one line of base64, also where base64 has no -w. It is printed as it is read, so a file that
// grew is cut where exec stops reading. A pipe's exit code is that of tr alone, so base64 hands its own over on
// fd 4 (tr's failure too), past tr's output on fd 5.
const BASE64_SH = `{ r=$( { { base64 <&3; echo $? >&4; } | tr -d '\\r\\n' >&5 || echo 1 >&4; } 4>&1 ); } 5>&1; [ "$r" = 0 ]`;
// Copies a picture (or a page to open) into the cache (named "<ms>-<tag>-<hash>.<ext>") and returns its app-home path.
// Changed by Andon: each copy has its own name, so two copies of one picture started in the same
// millisecond don't share a file, and a failed one removes only what it made. The tag is a count shared
// by every panel in the VM (as the git scans are), which no two copies here share, then 6 random hex digits.
async function cacheFile(root, path, on) {
  const { size, time } = await fileInfo(root, path, on);
  const file = under(root, partsOf(path).join("/"));
  if (size > MAX_IMAGE) throw new Error(`Too large to copy (${mib(size)})`);
  if (size === 0) throw new Error("This file is empty");
  const ext = file.split(".").pop().toLowerCase(), hash = fnv(`${on ?? ""}\0${file}\0${size}\0${time}`);
  const dir = `${appHome()}/${CACHE}`;
  await fs.mkdir(dir, { recursive: true });
  const hit = (await fs.readdir(dir)).find((n) => n.endsWith(`-${hash}.${ext}`));
  if (hit) return `${CACHE}/${hit}`;
  const copies = globalThis[Symbol.for("andon.filesPlus.copies")] ??= { n: 0 };
  const tag = (++copies.n).toString(16) + Math.floor(Math.random() * 0x1000000).toString(16).padStart(6, "0");
  const name = `${Date.now()}-${tag}-${hash}.${ext}`, out = `${dir}/${name}`;
  // Changed by Andon: a copy that fails or throws leaves neither the copy nor the base64 behind.
  let copied = false;
  try {
    let r;
    if (!on && psHere()) {
      r = await ps(null, openPs("$o = [IO.File]::Create($d); try { $f.CopyTo($o) } finally { $o.Close() }", "$d, "), out, root, ...partsOf(path));
      const said = r.stderr.trim();
      if (r.code !== 0) throw new Error(said === LINKED ? `${path} ${LINKED}` : `${path}: ${said || "Cannot copy this file"}`);
    } else {
      const bytes = (await readOpened(root, path, on, BASE64_SH,
        "$m = [IO.MemoryStream]::new(); $f.CopyTo($m); [Convert]::ToBase64String($m.ToArray())")).trim();
      if (!bytes) throw new Error("This file is empty");
      // Changed by Andon: the base64 must be the size stat read. A file that grew after stat is cut where exec
      // stops reading (8 MiB), and a cut copy would stay in the cache under the right file's hash.
      if (bytes.length !== 4 * Math.ceil(size / 3)) throw new Error("The file changed while it was copied: not copied");
      const text = `${out}.b64`;
      try {
        await fs.writeFile(text, bytes);
        // In WSL, sh gets the cache folder as its working folder, which exec turns into the distribution's path.
        r = psHere()
          ? await ps(null, "param($s, $d) [IO.File]::WriteAllBytes($d, [Convert]::FromBase64String([IO.File]::ReadAllText($s)))", text, out)
          : await exec("sh", ["-c", 'base64 -d "$1" > "$2"', "files-plus", `${name}.b64`, name], { cwd: dir });
      } finally { await fs.unlink(text).catch(() => {}); }
    }
    if (r.code !== 0) throw new Error(r.stderr.trim() || "Cannot copy this file");
    copied = true;
  } finally { if (!copied) await fs.unlink(out).catch(() => {}); }
  return `${CACHE}/${name}`;
}

// Opens a file on this computer with the system's default app (the browser, for a page).
// Only HTML files come here. Rejects with the reason when it can't open (openWith).
function openLocal(file) {
  return openWith(windows() ? file.replace(/\//g, "\\") : file);
}

// Drops cached pictures older than a week, and all but the newest 50.
async function pruneCache() {
  const dir = `${appHome()}/${CACHE}`;
  if (!(await fs.exists(dir))) return;
  const names = (await fs.readdir(dir)).filter((n) => /^\d+-/.test(n)).sort().reverse();
  for (const [i, n] of names.entries()) if (i >= KEEP || Date.now() - Number(n.split("-")[0]) > KEEP_MS) await fs.unlink(`${dir}/${n}`).catch(() => {});
}

async function directory(path, on) {
  const windowsDirectory = async () => {
    // Windows PowerShell otherwise uses the console code page; exec decodes UTF-8.
    // Links keep directory attributes even when dangling; check their target.
    // Other reparse points (OneDrive's folders) have no LinkType and are folders.
    // PowerShell reads curly single quotes as quotes too, so they're doubled like '.
    const r = await exec("powershell", ["-NoProfile", "-Command", "[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false); & { param($p) @(Get-ChildItem -LiteralPath $p -Force -ErrorAction Stop | Where-Object Name -ne '.git' | Select-Object -First 501 | ForEach-Object { @{ name=$_.Name; dir=($_.PSIsContainer -and (-not ($_.Attributes -band [IO.FileAttributes]::ReparsePoint) -or -not $_.LinkType -or ($_.Target -and [IO.Directory]::Exists(([IO.Path]::Combine([IO.Path]::GetDirectoryName($_.FullName), $_.Target[0])))))) } }) | ConvertTo-Json -Compress } '" + path.replace(/['‘’‚‛]/g, "$&$&") + "'"], { on });
    if (r.code !== 0) throw new Error(r.stderr || "Cannot list this folder");
    const result = JSON.parse(r.stdout || "[]");
    return Array.isArray(result) ? result : [result];
  };
  if (!on && window()?.platform === "windows" && !settings()?.wsl) return windowsDirectory();
  const script = 'n=0; for p in "$1"/* "$1"/.[!.]* "$1"/..?*; do [ -e "$p" ] || [ -L "$p" ] || continue; name=${p##*/}; [ "$name" = .git ] && continue; if [ -d "$p" ]; then kind=d; else kind=f; fi; printf "%s\\0%s\\0" "$kind" "$name"; n=$((n+1)); [ "$n" -gt 500 ] && break; done; test -d "$1"';
  let r;
  try { r = await exec("sh", ["-c", script, "files", path], { on }); }
  catch (e) {
    if (on && String(e).includes("cannot start sh: program not found")) return windowsDirectory();
    throw e;
  }
  if (r.code !== 0) throw new Error(r.stderr || "Cannot list this folder");
  const fields = r.stdout.split("\0"), out = [];
  for (let i = 0; i + 1 < fields.length; i += 2) out.push({ name: fields[i + 1], dir: fields[i] === "d" });
  return out;
}

export default class Files extends View {
  init(_props, cx) {
    this.saved = new Map();
    this.entries = new Map(); this.folders = new Set(); this.pending = new Set(); this.marks = {};
    this.refresh(cx);
    cx.timer.every(500, cx => this.refreshIfDue(cx));
    cx.spawn(async () => { await pruneCache().catch(() => {}); });
  }

  refreshIfDue(cx) {
    const active = window()?.active !== false, context = this.context;
    const refocused = active && this.windowActive === false;
    this.windowActive = active;
    if (!context) return;
    if (refocused && (context.dirtyAt || !context.watch)) context.catchUp = true;
    if (!active || this.loading) return;
    const now = Date.now();
    if (context.catchUp || (context.dirtyAt && now >= context.watchAt) || now >= context.pollAt) this.refresh(cx);
  }

  watch(root, context, cx) {
    if (context.on || context.watch?.root === root) return;
    context.watch?.pending?.cancel();
    const watch = { root };
    context.watch = watch;
    cx.spawn(async cx => {
      try {
        while (this.context === context && context.watch === watch) {
          watch.pending = watchFolder(root);
          const paths = await watch.pending;
          if (paths.length && context.watch === watch && this.current(context)) {
            context.dirtyAt = Date.now() + 1;
            this.refreshIfDue(cx);
          }
        }
      } catch {
        if (context.watch === watch) context.watch = null;
      }
    });
  }

  current(context) {
    return this.context === context && key() === context.key;
  }

  async loadFolder(path, context) {
    const { on, cwd: root } = context;
    const entries = await directory(path ? under(root, path) : root, on);
    if (!this.current(context) || (path && !this.folders.has(path))) return;
    const used = [...this.entries.entries()].filter(([p]) => p !== path).reduce((n, [, e]) => n + e.length, 0);
    this.entries.set(path, entries.slice(0, Math.max(0, Math.min(PER_FOLDER, TOTAL - used))).sort((a, b) => Number(b.dir) - Number(a.dir) || a.name.localeCompare(b.name)));
    if (entries.length > PER_FOLDER || used + entries.length > TOTAL) this.limited = true;
  }

  refresh(cx) {
    const { cwd, on } = location(), next = key();
    const visiting = next !== this.context?.key;
    if (visiting) {
      if (this.context) {
        this.saved.set(this.context.key, { folders: this.folders, file: this.file });
        this.context.watch?.pending?.cancel();
      }
      const saved = this.saved.get(next);
      this.context = { key: next, cwd, on, dirtyAt: 0 }; this.root = cwd; this.on = on; this.entries = new Map(); this.folders = new Set(saved?.folders);
      this.pending = new Set(); this.marks = {}; this.show(null); this.error = null; this.limited = false;
      this.loading = false;
      if (saved?.file) this.show(saved.file, cx);
    }
    const context = this.context;
    const now = Date.now();
    if (!cwd) {
      context.catchUp = false;
      context.dirtyAt = 0;
      context.pollAt = now + 10000;
      return;
    }
    if (this.loading) return;
    if (context.catchUp && !context.dirtyAt) context.dirtyAt = now + 1;
    const request = {
      after: visiting ? now + 1 : context.dirtyAt || (context.lastStatus ?? -1) + 1,
      visiting,
      urgent: visiting || context.catchUp,
      allowInactive: visiting,
    };
    context.catchUp = false;
    context.pollAt = context.watchAt = now + 10000;
    this.loading = true;
    this.limited = false;
    cx.spawn(async cx => {
      try {
        this.watch(cwd, context, cx);
        const dirtyAtListing = context.dirtyAt;
        for (const path of ["", ...this.folders]) {
          if (!this.current(context)) return;
          await this.loadFolder(path, context);
        }
        const top = await exec("git", ["rev-parse", "--show-toplevel"], { cwd, on }).catch(() => null);
        if (!this.current(context)) return;
        const marks = {};
        let covered = dirtyAtListing;
        if (top?.code === 0) {
          const root = top.stdout.trim();
          const scan = await repoStatus(root, on, request, cx, () => this.context === context);
          if (!scan || !this.current(context)) return;
          const { status, started, pollAt, watchAt } = scan;
          context.lastStatus = started;
          context.pollAt = pollAt;
          context.watchAt = watchAt;
          covered = Math.min(dirtyAtListing, started);
          if (request.urgent && request.after > started) context.catchUp = true;
          if (status?.code === 0) for (const entry of status.stdout.split("\0").filter(Boolean).slice(0, TOTAL)) {
            const xy = entry.slice(0, 2);
            marks[under(root, entry.slice(3))] = xy === "??" || xy.includes("A") ? "A" : xy.includes("U") ? "U" : xy.includes("D") ? "D" : "M";
          }
        } else {
          context.watchAt = Date.now();
        }
        if (!this.current(context)) return;
        if (context.dirtyAt <= covered) context.dirtyAt = 0;
        this.marks = marks; this.error = null;
      } catch (e) { if (this.current(context)) this.error = String(e); }
      finally {
        if (this.context === context) this.loading = false;
        cx.notify();
      }
    });
  }

  toggle(path, cx) {
    if (this.folders.has(path)) {
      for (const folder of [...this.folders]) if (folder === path || folder.startsWith(path + "/")) {
        this.folders.delete(folder);
        this.entries.delete(folder);
      }
    } else {
      this.folders.add(path);
      if (!this.entries.has(path) && !this.pending.has(path)) {
        const context = this.context;
        this.pending.add(path);
        cx.spawn(async cx => {
          try { await this.loadFolder(path, context); }
          catch (e) { if (this.current(context)) this.error = String(e); }
          finally { if (this.context === context) this.pending.delete(path); cx.notify(); }
        });
      }
    }
    cx.notify();
  }

  show(path, cx) {
    this.code?.release(); this.code = null; this.file = path; this.fileError = null; this.picture = null; this.diagram = null; this.markdown = null; this.html = null; this.browserError = null; this.linkAsk = null;
    if (!path || !cx) return;
    const context = this.context, root = this.root, on = this.on;
    if (isMermaid(path)) {
      cx.spawn(async cx => {
        try {
          const diagram = await cacheMermaid(root, path, on, this.room());
          if (this.file === path && this.current(context)) this.diagram = diagram;
          // The panel's width may have come in while it was drawing.
          if (this.diagram === diagram && diagram.room !== this.room()) this.show(path, cx);
        } catch (e) { if (this.file === path && this.current(context)) this.fileError = e instanceof Error ? e.message.split("\n").slice(0, 4).join("\n") : "Cannot draw this diagram"; }
        finally { cx.notify(); }
      });
      return;
    }
    if (isImage(path)) {
      cx.spawn(async cx => {
        try {
          const picture = await cacheFile(root, path, on);
          if (this.file === path && this.current(context)) this.picture = picture;
        } catch (e) { if (this.file === path && this.current(context)) this.fileError = e instanceof Error ? e.message : "Cannot preview this image"; }
        finally { cx.notify(); }
      });
      return;
    }
    cx.spawn(async cx => {
      try {
        const text = await readTextFile(under(root, path), { on });
        if (this.file !== path || !this.current(context)) return;
        if (text === null) { this.fileError = "This file is no longer available"; return; }
        if (text.includes("\0")) { this.fileError = "Binary file · no text preview"; return; }
        const t = theme(), ext = path.includes(".") ? path.split(".").pop() : "txt";
        this.code = EditorState.new({ language: LANG[ext] ?? ext, readonly: true,
          value: text.length > 400000 ? text.slice(0, 400000) + "\n… (file truncated)" : text,
          syntax: { keyword: t.ansi5, string: t.ansi2, comment: t.dim, function: t.ansi4, type: t.ansi3, number: t.ansi1, constant: t.ansi6 } });
        if (isMarkdown(path)) this.renderMarkdown(path, text, context, cx);
        if (isHtml(path) && text.length <= MAX_HTML) this.html = htmlBody(text);
      } catch { if (this.file === path && this.current(context)) this.fileError = "Cannot preview this file (binary, too large, or unreadable)"; }
      finally { cx.notify(); }
    });
  }

  // files-plus: cuts the Markdown into blocks and draws its diagrams and pictures; the source view stays in this.code.
  renderMarkdown(path, text, context, cx) {
    const root = this.root, on = this.on, room = this.room();
    const blocks = markdownBlocks(text);
    this.markdown = { path, text, room, blocks };
    for (const b of blocks) {
      if (b.kind === "md") continue;
      cx.spawn(async cx => {
        try {
          if (b.kind === "mermaid") b.diagram = await drawMermaid(b.text, room);
          else {
            const target = relative(path, b.src);
            if (target === null) throw new Error(`${b.src} is outside this folder`);
            b.picture = await cacheFile(root, target, on);
          }
        } catch (e) { b.error = e instanceof Error ? e.message.split("\n").slice(0, 4).join("\n") : "Cannot draw this"; }
        if (this.markdown?.blocks === blocks && this.current(context)) cx.notify();
      });
    }
  }

  // A clicked link: web links to the browser, links to files in this folder open here.
  followLink(url, cx) {
    if (/^https?:/i.test(url)) return this.openLink(url, cx);
    const bare = decodeURI(url.replace(/^file:\/\//i, "").split("#")[0]);
    if (!bare) return;
    const root = (this.root ?? "").replace(/\\/g, "/");
    const inside = bare.replace(/\\/g, "/").startsWith(root + "/") ? bare.replace(/\\/g, "/").slice(root.length + 1) : relative(this.file ?? "", bare);
    if (inside) { this.show(inside, cx); cx.notify(); }
  }

  // Changed by Andon: a web link that doesn't open says why, where the page's own Open in browser does.
  openLink(url, cx) {
    // Only the last link clicked, while its file is still shown, may show its error (show() clears it).
    const ask = this.linkAsk = {}, context = this.context;
    this.browserError = null;
    cx.spawn(async cx => {
      try { await openWeb(url); }
      catch (e) { if (this.linkAsk === ask && this.current(context)) this.browserError = e instanceof Error ? e.message : "Cannot open this link"; }
      finally { cx.notify(); }
    });
  }

  markdownView(colors) {
    const t = /** @type {Record<string, `#${string}`>} */ (colors);
    const m = this.markdown, d = this.room();
    return v_flex().id("files-markdown").flex_1().min_h(0).p(14).gap(10).overflow_y_scrollbar()
      .when(Boolean(this.browserError), el => el.child(div().id("files-link-error").text_size(11.5).text_color(t.ansi1).child(this.browserError)))
      .children(m.blocks.map((b, i) => b.kind === "md"
        ? TextView.markdown(`files-md-${i}`, b.text).selectable(true).on_link_click((url, cx) => this.followLink(url, cx))
        : b.error ? div().p(8).rounded(6).bg(t.surface).text_size(12).text_color(t.dim).child(b.error)
        : b.diagram ? h_flex().justify_center().child(image(b.diagram.path).w(b.diagram.width).h(b.diagram.height).flex_none())
        : b.picture ? h_flex().justify_center().child(image(b.picture).max_w(d))
        : div().text_size(12).text_color(t.dim).child(b.kind === "mermaid" ? "Drawing diagram…" : "Loading image…")));
  }

  // files-plus: the page as text; how it looks is the browser's.
  htmlView(colors) {
    const t = /** @type {Record<string, `#${string}`>} */ (colors);
    return v_flex().id("files-html").flex_1().min_h(0).overflow_y_scrollbar()
      .child(div().px(14).py(6).flex_none().border_b(1).border_color(t.border).text_size(11.5).text_color(this.browserError ? t.ansi1 : t.dim)
        .child(this.browserError ?? "Styles and scripts are not shown here. Open in browser to see the page as made."))
      .child(div().p(14).child(TextView.html("files-html-page", this.html).selectable(true).on_link_click((url, cx) => this.followLink(url, cx))));
  }

  // files-plus: the HTML file in the browser, as it was made. Only on a click, since its scripts run there.
  openInBrowser(cx) {
    const path = this.file, root = this.root, on = this.on, context = this.context;
    if (!path || !isHtml(path)) return;
    this.browserError = null;
    cx.spawn(async cx => {
      // With the terminals in WSL the file is in the distribution, so Windows opens a copy, as from another machine.
      const copy = on || (windows() && !psHere());
      try { await openLocal(copy ? `${appHome()}/${await cacheFile(root, path, on)}` : await unlinked(root, path, on)); }
      catch (e) { if (this.file === path && this.current(context)) this.browserError = e instanceof Error ? e.message : "Cannot open this page"; }
      finally { cx.notify(); }
    });
  }

  // files-plus: the width a diagram may take in the panel, in the units sizes are given in:
  // on_size_change reports the panel as shown, and the app's zoom multiplies every size a mod sets.
  room() {
    const zoom = Number(settings().zoom) || 1;
    return Math.max(80, Math.round((this.width ?? 360) / zoom - 24));
  }

  rows(prefix, depth, out, t) {
    if (out.length >= TOTAL || depth > 40) return out;
    for (const entry of this.entries.get(prefix) ?? []) {
      if (out.length >= TOTAL) break;
      const path = prefix ? `${prefix}/${entry.name}` : entry.name, open = this.folders.has(path), mark = this.marks[under(this.root, path)];
      out.push(h_flex().id(`file-${path}`).h(28).flex_none().pl(8 + depth * 18).pr(8).gap(7).items_center().rounded(7).cursor_pointer().hover(s => s.bg(t.hover))
        .on_click((_e, cx) => entry.dir ? this.toggle(path, cx) : this.show(path, cx))
        .child(entry.dir ? svg(`mods/files-plus/chevron-${open ? "down" : "right"}.svg`).size(12).flex_none().text_color(t.dim) : div().w(12).flex_none())
        .child(svg(`mods/files-plus/${entry.dir ? "folder" : "file"}.svg`).size(14).flex_none().text_color(t.muted))
        .child(div().flex_1().min_w(0).truncate().child(entry.name))
        .when(Boolean(mark), el => el.child(div().text_size(11).text_color(mark === "A" ? t.ansi2 : mark === "D" || mark === "U" ? t.ansi1 : t.blocked).child(mark))));
      if (entry.dir && open) this.rows(path, depth + 1, out, t);
    }
    return out;
  }

  render(cx) {
    if (key() !== this.context?.key) this.refresh(cx);
    else this.refreshIfDue(cx);
    const t = theme();
    const font = this.code ? settings() : null;
    const bare = props()?.bare === true;
    const d = this.diagram, md = this.markdown && !this.source, page = this.html !== null && !this.source, c =/** @type {Record<string, `#${string}`>} */ (t);
    // files-plus: diagrams are drawn to fit the panel; after a resize, draw them again.
    return v_flex().id("files").on_size_change((size, cx) => {
      this.width = size.width;
      if (this.diagram && this.diagram.room !== this.room()) this.show(this.file, cx);
      if (this.markdown && this.markdown.room !== this.room()) this.renderMarkdown(this.markdown.path, this.markdown.text, this.context, cx);
    }).size_full().min_h(0).overflow_hidden().text_color(t.foreground).text_size(13)
      .when(!bare, el => el.rounded(10).bg(t.background).border_1().border_color(t.border))
      .child(h_flex().h(bare ? 32 : 42).flex_none().px(14).gap(8).items_center()
        .when(bare, el => el.text_size(12.5))
        .when(!bare, el => el.border_b(1).border_color(t.border))
        .when(Boolean(this.file), el => el.child(div().id("files-back").w(20).cursor_pointer().text_color(t.muted).on_click((_e, cx) => { this.show(null); cx.notify(); }).child("←")))
        .child((bare ? div().font_medium() : div().font_semibold()).child("Files"))
        .when(Boolean(this.file && isHtml(this.file)), el => el.child(div().id("files-open-browser").px(6).rounded(5).text_size(11.5).text_color(c.muted).cursor_pointer()
          .hover(s => s.bg(c.hover).text_color(c.foreground))
          .on_click((_e, cx) => this.openInBrowser(cx))
          .child("Open in browser")))
        .when(Boolean(this.markdown) || this.html !== null, el => el.child(div().id("files-md-mode").px(6).rounded(5).text_size(11.5).text_color(c.muted).cursor_pointer()
          .hover(s => s.bg(c.hover).text_color(c.foreground))
          .on_click((_e, cx) => { this.source = !this.source; cx.notify(); })
          .child(this.source ? "Preview" : "Source")))
        .child(div().flex_1().min_w(0).truncate().text_right().text_size(bare ? 12.5 : 12).text_color(t.dim).child(this.file ?? this.root?.split(/[\\/]/).pop() ?? "")))
      .when(!this.file, el => el.child(v_flex().id("files-tree").flex_1().min_h(0).overflow_y_scrollbar().p(6).children(this.rows("", 0, [], t))
        .when(Boolean(this.error) || !this.entries.get("")?.length, el => el.child(div().p(8).text_size(12).text_color(t.dim).child(this.error || (this.loading ? "Loading files…" : this.root ? "No files" : "No folder"))))
        .when(this.limited, el => el.child(div().p(8).text_size(11).text_color(t.dim).child("File list limited to 500 entries per folder and 5,000 total")))))
      .when(Boolean(this.file), el => el.child(md ? this.markdownView(t)
        : page ? this.htmlView(t)
        : this.code ? Editor.new(this.code).font_family(font.font_family).text_size(font.font_size).flex_1().min_h(0)
        : d ? v_flex().id("files-diagram").flex_1().min_h(0).p(12).items_center().overflow_y_scrollbar().child(image(d.path).w(d.width).h(d.height).flex_none())
        : this.picture ? v_flex().id("files-picture").flex_1().min_h(0).p(12).items_center().overflow_y_scrollbar().child(image(this.picture).max_w_full())
        : div().p(12).text_color(t.dim).child(this.fileError || "Loading file…")));
  }
}

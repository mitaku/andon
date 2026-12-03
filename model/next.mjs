// model/next.mjs: 壊した見本（broken/）の BrokenNext が、本物のモデル（IssueLife.tla）の Next の行動を並べているかを確かめる。
// model/check が打つ。Node の標準だけを使う。
//   node next.mjs <IssueLife.tla> <見本.tla>…
// 見本は本物の Next を写し、壊した行動だけを替える。本物にあとから行動を足すと、見本の写しから抜けたまま残りやすい。
// 抜けた行動があると、見本は本物と別の動きを調べることになり、壊したものと別の理由で落ちたり落ちなかったりする。
// 本物の Next の行動のうち BrokenNext に並べないものは、見本に「\* OMIT <行動> <理由>」の行で理由を書く（壊した行動に替えた・
// 並べると別の理由で落ちる、など）。次のどれかなら、見本ごとに FAIL の行を書いて終了コード 1:
//   - 本物の Next の行動が BrokenNext に無く、その行動の OMIT の行も無い（理由の無い抜け）
//   - OMIT の行に理由が無い・同じ行動の OMIT の行が 2 つある
//   - OMIT の行の行動が本物の Next に無い（名前違いか、消えた行動）・BrokenNext に並んでいる（古い行）
//   - 本物の Next に無い行動を BrokenNext に並べていて、その行動を見本で定義していない（本物の Next から外した行動が見本に残っている）
//   - BrokenSpec が BrokenNext で歩まない（BrokenNext を比べても、検査器が回す動きと別のものを比べることになる）
//   - Next・BrokenNext が「\/ <行動> \/ <行動> …」の形で読めない（TLA+ の予約語・名前でない語・ブロックの注釈がある）
// 守っていれば、見本ごとに ok の行を書いて 0。
import { readFileSync } from "node:fs";
import { basename } from "node:path";

const [realPath, ...samples] = process.argv.slice(2);
if (!realPath || samples.length === 0) {
  console.error("使い方: node next.mjs <IssueLife.tla> <見本.tla>…");
  process.exit(2);
}

// define(lines, name): 「<name> ==」で始まる定義の本文。続きは、次に行の頭から書いた行（次の定義・「====」など）の手前まで。
// 空行・行の頭からの注釈「\*」・行の頭からの「\/」は本文の続きに数える（検査器は空行や注釈をはさんだ定義も読む）。
// 行の注釈は除く。無ければ null、2 つあれば例外
const define = (lines, name) => {
  const head = new RegExp(`^${name} ==(.*)$`);
  const at = lines.flatMap((l, i) => (head.test(l) ? [i] : []));
  if (at.length === 0) return null;
  if (at.length > 1) throw new Error(`${name} の定義が ${at.length} つある`);
  const body = [lines[at[0]].match(head)[1]];
  for (let i = at[0] + 1; i < lines.length && /^(\s|\\\*|\\\/|$)/.test(lines[i]); i++) body.push(lines[i]);
  return body.map((l) => l.replace(/\\\*.*$/, "")).join("\n");
};
// TLA+ の予約語。「\/ IF FALSE THEN <行動> ELSE …」のように、行動を並べたように見えて歩まない書き方を断る
const reserved = new Set(
  ("ASSUME ASSUMPTION AXIOM BOOLEAN CASE CHOOSE CONSTANT CONSTANTS DOMAIN ELSE ENABLED EXCEPT EXTENDS FALSE IF IN INSTANCE " +
    "LAMBDA LET LOCAL MODULE OTHER RECURSIVE STRING SUBSET THEN THEOREM TRUE UNCHANGED UNION VARIABLE VARIABLES WITH").split(" "),
);
// actions(text, name): 「\/ <行動> \/ <行動> …」の本文から行動の名前を読む。名前でない語・予約語があれば例外
const actions = (text, name) => {
  if (/\(\*/.test(text)) throw new Error(`${name} にブロックの注釈「(*」がある（読めない）`);
  const words = text.split(/\\\/|\s+/).filter((w) => w !== "");
  const bad = words.filter((w) => !/^[A-Za-z_][A-Za-z0-9_]*$/.test(w) || reserved.has(w) || /^(WF|SF)_/.test(w));
  if (bad.length > 0) throw new Error(`${name} が「\\/ <行動> \\/ <行動> …」の形でない（行動の名前でない語: ${bad.join(" ")}）`);
  if (words.length === 0) throw new Error(`${name} に行動が無い`);
  return words;
};

let real;
try {
  const text = define(readFileSync(realPath, "utf8").split("\n"), "Next");
  if (text === null) throw new Error("Next の定義が無い");
  real = actions(text, "Next");
} catch (e) {
  console.error(`FAIL 本物の Next が読めない（${realPath}）: ${e.message}`);
  process.exit(1);
}
const realSet = new Set(real);

let failed = false;
for (const path of samples) {
  const name = basename(path, ".tla");
  const problems = [];
  const lines = readFileSync(path, "utf8").split("\n");
  let have = new Set();
  try {
    const text = define(lines, "BrokenNext");
    if (text === null) throw new Error("BrokenNext の定義が無い");
    have = new Set(actions(text, "BrokenNext"));
    const spec = define(lines, "BrokenSpec");
    if (spec === null) throw new Error("BrokenSpec の定義が無い");
    if (!/\[\]\[BrokenNext\]_vars/.test(spec)) throw new Error("BrokenSpec が [][BrokenNext]_vars で歩まない");
  } catch (e) {
    problems.push(e.message);
  }
  const omit = new Map();
  for (const l of lines) {
    const m = l.match(/^\\\* OMIT(?:\s+(\S+))?(?:\s+(.*))?$/);
    if (!m) continue;
    const [, action, reason = ""] = m;
    if (!action) {
      problems.push("行動の名前の無い OMIT の行がある");
      continue;
    }
    if (omit.has(action)) problems.push(`${action} の OMIT の行が 2 つある`);
    if (reason.trim() === "") problems.push(`${action} の OMIT の行に理由が無い`);
    omit.set(action, reason.trim());
    if (!realSet.has(action)) problems.push(`OMIT の行の ${action} が本物の Next に無い（名前違いか、消えた行動）`);
    else if (have.has(action)) problems.push(`OMIT の行の ${action} を BrokenNext に並べている（古い OMIT の行を消す）`);
  }
  if (have.size > 0) {
    // 本物の Next に無い行動は、見本が定義した行動（壊した行動）だけを並べてよい
    const own = new Set(lines.flatMap((l) => l.match(/^([A-Za-z_][A-Za-z0-9_]*)\s*(\(.*\))?\s*==/)?.slice(1, 2) ?? []));
    for (const a of have) {
      if (!realSet.has(a) && !own.has(a)) {
        problems.push(`本物の Next に無い行動 ${a} を BrokenNext に並べている（見本で定義した行動でない。本物の Next から外した行動なら見本からも外す）`);
      }
    }
    const missing = real.filter((a) => !have.has(a) && !omit.has(a));
    if (missing.length > 0) {
      problems.push(
        `本物の Next の行動 ${missing.join("・")} を BrokenNext に並べておらず、並べない理由（\\* OMIT <行動> <理由>）も無い`,
      );
    }
  }
  if (problems.length > 0) {
    failed = true;
    for (const p of problems) console.error(`FAIL 見本 ${name}: ${p}`);
    continue;
  }
  const kept = real.filter((a) => have.has(a)).length;
  console.log(`ok   見本 ${name} の BrokenNext は、本物の Next の行動 ${real.length} 個のうち ${kept} 個を並べ、${real.length - kept} 個は理由つきで並べない`);
}
process.exit(failed ? 1 : 0);

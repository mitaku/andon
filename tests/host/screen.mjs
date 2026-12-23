// The App mods Andon ships for the screen (inbox, kanban-board, context-header, files-plus, waiting) and the
// andon layout: their JavaScript parses, the layout carries the naming block, and the two places
// changed for Andon behave (context-header's name, kanban-board's ledger lookup) against a fake API.
import assert from 'node:assert/strict';
import { readFile, readdir, mkdtemp, mkdir, writeFile, symlink, rm, unlink, access, chmod } from 'node:fs/promises';
import os from 'node:os';
import { spawnSync as runSync } from 'node:child_process';
import path from 'node:path';
import vm from 'node:vm';

import { deck, textsOf, svgOf } from './streamdeck-fake.mjs';
import { fromMod } from './from-mod.mjs';

const HOST = 'package/host';
const MODS = ['andon', 'inbox', 'kanban-board', 'context-header', 'files-plus', 'waiting'];
let failed = 0;
// A check whose await never settles would leave nothing to run, and node would exit with code 13
// without a FAIL line. Race each check against a limit so it fails loudly instead. The limit is on the
// wait since the last command came back, not on the whole check: a check that runs many commands takes
// long on a busy machine, though each of them returns.
const CHECK_LIMIT_MS = Number(process.env.SCREEN_CHECK_LIMIT_MS) || 10000;
const restarts = new Set();
// Every command of the checks runs through here. One that never returns is ended by its own `timeout`.
function spawnSync(...a) {
  const r = runSync(...a);
  for (const restart of restarts) restart();
  return r;
}
async function limited(fn, ms) {
  let timer, restart;
  const limit = new Promise((_, reject) => {
    restart = () => { clearTimeout(timer); timer = setTimeout(() => reject(new Error(`${ms / 1000} 秒以内に終わらない（待ちが返らない）`)), ms); };
  });
  restart();
  restarts.add(restart);
  try { return await Promise.race([fn(), limit]); }
  finally { restarts.delete(restart); clearTimeout(timer); }
}
// SCREEN_ONLY runs only the checks whose name holds it (to record one check by itself).
async function check(name, fn) {
  if (process.env.SCREEN_ONLY && !name.includes(process.env.SCREEN_ONLY)) return;
  try { await limited(fn, CHECK_LIMIT_MS); console.log(`ok   ${name}`); }
  catch (e) { failed++; console.log(`FAIL ${name}: ${e.message}`); }
}

await check('場面の上限: command が返り続ける間は、合計が上限を超えても落ちない。返らない待ちは、command が返ったあとでも理由を出して落ちる', async () => {
  const slow = async (times) => {
    for (let i = 0; i < times; i++) {
      assert.equal(spawnSync('sh', ['-c', 'sleep 0.4']).status, 0);
      await new Promise((r) => setTimeout(r, 0));
    }
  };
  const started = Date.now();
  await limited(() => slow(4), 1000);
  assert.ok(Date.now() - started > 1000, '合計が上限を超えていない（何も見ていない）');
  const never = /^1 秒以内に終わらない（待ちが返らない）$/;
  await assert.rejects(limited(() => new Promise(() => {}), 1000), { message: never });
  await assert.rejects(limited(async () => { await slow(1); await new Promise(() => {}); }, 1000), { message: never });
});

async function files(dir) {
  const out = [];
  for (const e of await readdir(dir, { withFileTypes: true })) {
    const p = path.join(dir, e.name);
    if (e.isDirectory()) out.push(...await files(p)); else out.push(p);
  }
  return out;
}

await check('画面の mod の JavaScript は構文が通る（node --check）', async () => {
  for (const mod of MODS) {
    const js = (await files(`${HOST}/${mod}`)).filter(f => /\.m?js$/.test(f));
    assert.ok(js.some(f => f.endsWith('/main.js')), `${mod} に main.js が無い`);
    for (const f of js) {
      const r = spawnSync(process.execPath, ['--check', f], { encoding: 'utf8' });
      assert.equal(r.status, 0, `${f}: ${r.stderr}`);
    }
  }
});

await check('画面の mod の mod.json・keys.json は JSON', async () => {
  for (const mod of MODS) {
    for (const f of (await files(`${HOST}/${mod}`)).filter(f => /\/(mod|keys)\.json$/.test(f))) {
      JSON.parse(await readFile(f, 'utf8'));
    }
  }
});

await check('レイアウト andon は名前付けの block（andon-names・mod andon）を持ち、同梱の mod を指す', async () => {
  const layout = JSON.parse(await readFile(`${HOST}/layouts/andon.json`, 'utf8'));
  const blocks = [];
  const walk = n => { if (n.type === 'block') blocks.push(n); (n.children ?? []).forEach(walk); };
  walk(layout);
  const names = blocks.filter(b => b.id === 'andon-names');
  assert.equal(names.length, 1, 'andon-names の block が1つでない');
  assert.equal(names[0].content?.mod, 'andon');
  const used = JSON.stringify(layout);
  for (const mod of ['inbox', 'context-header', 'files-plus', 'waiting']) assert.ok(used.includes(`"mod":"${mod}"`), `${mod} を指していない`);
  assert.equal(layout.preview, 'layouts/andon.svg');
});

// Every herdr export the mods import, doing nothing; a test overrides what it looks at.
const FAKE_HERDR = Object.fromEntries(['settings', 'appHome', 'agents', 'terminals', 'panes', 'spaces', 'focused', 'exec', 'readTextFile', 'watchFolder',
  'run', 'theme', 'props', 'closeOverlay', 'window', 'home', 'hc', 'notify', 'shared', 'setShared', 'layout'].map((k) => [k, () => null]));

const el = new Proxy(function () {}, { get: (_t, k) => (k === 'then' ? undefined : () => el), apply: () => el });
const NO_UI = { View: class {}, div: () => el, svg: () => el, image: () => el, v_flex: () => el, h_flex: () => el, TextView: {} };

// Elements that remember what was called on them: { kind, file, calls: [[method, args]], kids }.
// `when` runs its branch when the condition holds, as the App does.
function recordingUi() {
  const make = (kind, file) => {
    const node = { kind, file, calls: [], kids: [] };
    const p = new Proxy(node, { get: (t, k) => {
      if (k in t) return t[k];
      if (k === 'then') return undefined;
      return (...a) => {
        t.calls.push([k, a]);
        if (k === 'child' && a[0] && typeof a[0] === 'object') t.kids.push(a[0]);
        if (k === 'children') t.kids.push(...a[0]);
        if (k === 'when' && a[0]) a[1](p);
        return p;
      };
    } });
    return p;
  };
  return { View: class {}, div: () => make('div'), svg: (f) => make('svg', f), image: (f) => make('image', f), v_flex: () => make('flex'), h_flex: () => make('flex'), TextView: {} };
}
const walk = (n, out = []) => { out.push(n); n.kids.forEach((k) => walk(k, out)); return out; };
const args = (n, method) => n.calls.filter(([k]) => k === method).map(([, a]) => a);
const last = (n, method) => args(n, method).at(-1)?.[0];
const byId = (root, id) => walk(root).find((n) => last(n, 'id') === id);

// Loads a mod's main.js in a VM with fake herdr, gpui and fs modules. Relative imports are loaded too.
async function load(dir, herdr, ui = NO_UI, globals = {}, fsMod = {}) {
  const context = vm.createContext({ console, ...globals });
  const synthetic = (exports) => new vm.SyntheticModule(Object.keys(exports), function () {
    for (const [k, v] of Object.entries(exports)) this.setExport(k, v);
  }, { context });
  const known = {
    herdr: synthetic({ ...FAKE_HERDR, ...herdr }),
    'gpui-kit': synthetic({ View: ui.View, div: ui.div, svg: ui.svg, image: ui.image }),
    'gpui-base': synthetic({ v_flex: ui.v_flex, h_flex: ui.h_flex, TextView: ui.TextView, Editor: class {}, EditorState: class {} }),
    'fs/promises': synthetic({ readdir: async () => [], exists: async () => false, ...fsMod }),
  };
  const cache = new Map();
  const source = async (file) => {
    if (!cache.has(file)) cache.set(file, new vm.SourceTextModule(await readFile(file, 'utf8'), { context, identifier: file }));
    return cache.get(file);
  };
  const main = await source(`${dir}/main.js`);
  await main.link(async (spec, ref) => known[spec] ?? source(path.join(path.dirname(ref.identifier), spec)));
  await main.evaluate();
  return main.namespace;
}

await check('fromMod: mod が返した配列・Map・Error を今の realm に写し、deepEqual と instanceof で比べられる。関数を含む値は理由を出して投げる', async () => {
  const tmp = await mkdtemp(path.join(os.tmpdir(), 'from-mod-'));
  try {
    await writeFile(`${tmp}/main.js`, [
      'export const rows = [{ id: "S-0008", wait: "merge" }];',
      'export const waits = new Map([["sample-site/S-0008", "merge"]]);',
      'export const failure = new TypeError("spawn andon ENOENT");',
      'export const withFn = { id: "S-0008", open() {} };',
    ].join('\n'));
    const ns = await load(tmp, {});
    // The realm gap is real: without fromMod the same contents don't compare equal.
    assert.throws(() => assert.deepEqual(ns.rows, [{ id: 'S-0008', wait: 'merge' }]), 'VM の配列が deepEqual で通った（realm の違いを見ていない）');
    assert.ok(!(ns.failure instanceof Error), 'VM の Error が instanceof Error で通った（realm の違いを見ていない）');
    assert.deepEqual(fromMod(ns.rows), [{ id: 'S-0008', wait: 'merge' }]);
    assert.deepEqual(fromMod(ns.waits), new Map([['sample-site/S-0008', 'merge']]));
    const e = fromMod(ns.failure);
    assert.ok(e instanceof TypeError, '写した Error が今の realm の TypeError でない');
    assert.equal(e.message, 'spawn andon ENOENT');
    assert.throws(() => fromMod(ns.withFn), /^Error: fromMod can't copy the mod's value into this realm \(.*\); compare its fields one by one$/);
  } finally { await rm(tmp, { recursive: true, force: true }); }
});

await check('context-header: Andon の担当・レビュアー・Chief Engineer はラベル issue から名付け（task は読まない）、2行目で名前を繰り返さない', async () => {
  let paneList = [], termList = [], spaceList = [], current = null;
  const { default: Header } = await load(`${HOST}/context-header`, {
    panes: () => paneList, terminals: () => termList, spaces: () => spaceList, props: () => ({ pane: current }),
    run: () => {}, theme: () => ({}), home: () => '/home/sample', hc: async () => ({ code: 0 }), notify: () => {},
  });
  const program = { name: 'Claude Code', key: 'claude' };
  spaceList = [
    { id: 'andon-sample-site-A-0002', name: 'A-0002 Fix login', tabs: [{ id: 'andon-sample-site-A-0002', name: 'A-0002', named: true }] },
    { id: 'andon-sample-site', name: 'sample-site', tabs: [
      { id: 'andon-sample-site-cos', name: 'CoS', named: true },
      { id: 'andon-sample-site-A-0001', name: 'CE A-0001 Billing design', named: true },
    ] },
  ];
  const at = (pane, terminal, tab, labels) => {
    paneList.push({ pane, terminal, tab, status: 'idle', title: '✳ something', program, cwd: '/home/sample/x' });
    termList.push({ address: terminal, state: 'live', labels });
  };
  at('p1', 't1', 'andon-sample-site-A-0002', { project: 'sample-site', issue: 'A-0002', title: 'Fix login' });
  at('p2', 't2', 'andon-sample-site-A-0002', { project: 'sample-site', issue: 'A-0003', title: 'Review  of\tA-0002' });
  at('p3', 't3', 'andon-sample-site-A-0001', { project: 'sample-site', role: 'chief-engineer', issue: 'A-0001', title: 'Billing design' });
  at('p4', 't4', 'andon-sample-site-cos', { project: 'sample-site', role: 'chief-of-staff' });
  // The old label task= is not read (ADR-0008 決めたこと 7).
  at('p5', 't5', 'andon-sample-site-A-0009', { project: 'sample-site', task: 'A-0009', title: 'Old label' });
  const facts = (pane) => { current = pane; const h = new Header(); return h.facts(); };
  let f = facts('p1');
  assert.equal(f.name, 'A-0002 Fix login');
  assert.equal(f.project, 'sample-site');
  f = facts('p2');
  assert.equal(f.name, 'A-0003 Review of A-0002', 'レビュアーは担当の tab の名前で呼ばない');
  f = facts('p3');
  assert.equal(f.name, 'CE A-0001 Billing design');
  f = facts('p4');
  assert.equal(f.name, 'CoS', 'Chief of Staff は andon mod が付けた tab の名前');
  assert.equal(f.project, '', 'Chief of Staff の Space はプロジェクトの名前なので、2行目で繰り返さない');
  f = facts('p5');
  assert.ok(!String(f.name).includes('A-0009'), `ラベル task= から名付けた: ${f.name}`);
});

// Herdr App 0.1.19 shows the folder and branch in its own pane header, and machines, Spaces and tabs
// elsewhere; line 2 keeps only what the App doesn't show: the blocked agent's message, else the
// Andon project of an issue's terminal (a role's Space is already named after the project).
await check('context-header: 2行目は App が出さないものだけ（blocked の問い、無ければ担当・レビュアーの Andon のプロジェクト）。場所・タブ・ブランチ・フォルダを見出しのどこにも出さない', async () => {
  let paneList = [], termList = [], spaceList = [], current = null;
  const ui = recordingUi();
  const { default: Header } = await load(`${HOST}/context-header`, {
    panes: () => paneList, terminals: () => termList, spaces: () => spaceList, props: () => ({ pane: current }),
    run: () => {}, theme: () => ({}), home: () => '/home/sample', hc: async () => ({ code: 0 }), notify: () => {},
  }, ui);
  const program = { name: 'Claude Code', key: 'claude' };
  spaceList = [
    { id: 's1', name: 'Space One', machine: 'box', tabs: [{ id: 'tb1', name: 'Tab One', named: false }, { id: 'tb2', name: 'Tab Two', named: false }] },
  ];
  const at = (pane, terminal, tab, extra, term) => {
    paneList.push({ pane, terminal, tab, status: 'idle', title: '✳ something', program, cwd: '/home/sample/work/repo', branch: 'feature-x', ...extra });
    termList.push({ address: terminal, state: 'live', ...term });
  };
  at('p1', 'box/t1', 'tb1', {}, { labels: { project: 'sample-site', issue: 'A-0002', title: 'Fix login' } });
  at('p2', 'box/t2', 'tb1', { status: 'blocked' }, { labels: { project: 'sample-site', issue: 'A-0003', title: 'Ask' }, report: { kind: 'question', msg: 'Which  way?' } });
  at('p3', 'box/t3', 'tb2', { title: 'zsh', status: null, program: { name: 'zsh', key: 'zsh' } }, { labels: {} });
  at('p4', 'box/t4', 'tb2', {}, { labels: { project: 'sample-site', role: 'chief-of-staff' } });
  at('p5', 'box/t5', 'tb2', {}, { labels: { project: 'sample-site', role: 'chief-engineer', issue: 'A-0001', title: 'Billing design' } });
  at('p6', 'box/t6', 'tb2', {}, { labels: { project: 'sample-site' } });
  const draw = (pane) => { current = pane; return new Header().render({}); };
  const strings = (n) => walk(n).flatMap((x) => args(x, 'child').map((a) => a[0])).filter((c) => typeof c === 'string');
  // Every string handed to any element (text, tooltip, ...), but not ids.
  const handed = (n) => walk(n).flatMap((x) => x.calls.filter(([k]) => k !== 'id').flatMap(([, a]) => a)).filter((c) => typeof c === 'string');
  const banned = ['box', 'Space One', 'Tab One', 'Tab Two', 'feature-x', 'repo', '/home/sample', '~', 'This computer'];
  for (const [pane, header, second] of [
    ['p1', ['A-0002 Fix login', 'sample-site'], 'sample-site'],
    ['p2', ['A-0003 Ask', 'Question', 'Which way?'], 'Which way?'],
    ['p3', ['zsh', ''], ''],
    ['p4', ['something', ''], ''],
    ['p5', ['CE A-0001 Billing design', ''], ''],
    ['p6', ['something', ''], ''],
  ]) {
    const tree = draw(pane);
    assert.deepEqual(fromMod(strings(tree)), header, `${pane} の見出しの文`);
    assert.equal(strings(tree.kids.at(-1)).join(''), second, `${pane} の2行目`);
    const all = handed(tree);
    for (const b of banned) assert.ok(!all.some((s) => s.includes(b)), `${pane} の見出しに ${b} が渡る: ${JSON.stringify(all)}`);
  }
});

await check('kanban-board: version のある kanban/ だけを kanban とみなし、symlink・大きすぎるファイル・alias の入れ子を読む前に拒む（固定 script を本物の sh で）', async () => {
  const tmp = await mkdtemp(path.join(os.tmpdir(), 'kanban-board-'));
  try {
    const put = async (p, text) => { await mkdir(path.dirname(p), { recursive: true }); await writeFile(p, text); };
    const plant = `${tmp}/plant`, ledger = `${plant}/projects/sample-site/kanban`;
    await put(`${tmp}/secret.txt`, 'SECRET-OUTSIDE\n');
    await put(`${tmp}/outside/issue.yaml`, 'title: SECRET-OUTSIDE\n');
    await put(`${ledger}/config.yaml`, 'version: 3\nchief_of_staff: t2\nrepos: [github.com/sample/repo]\n');
    await put(`${ledger}/issues/A-0001/issue.yaml`, 'title: Fine\nstatus: todo\n');
    await put(`${ledger}/issues/A-0001/report.md`, '# Report\n');
    await symlink(`${tmp}/secret.txt`, `${ledger}/issues/A-0001/brief.md`);
    // A short issue.yaml whose aliases nest 22 deep: 4M copies if expanded.
    let bomb = 'a0: &a0 [x]\n';
    for (let i = 1; i <= 22; i++) bomb += `a${i}: &a${i} [*a${i - 1}, *a${i - 1}]\n`;
    await put(`${ledger}/issues/A-0002/issue.yaml`, bomb);
    await mkdir(`${ledger}/issues/A-0003`);
    await symlink(`${tmp}/secret.txt`, `${ledger}/issues/A-0003/issue.yaml`);
    await symlink(`${tmp}/outside`, `${ledger}/issues/A-0004`);
    await put(`${ledger}/issues/A-0005/issue.yaml`, `title: big\nnote: ${'x'.repeat(300 * 1024)}\n`);
    await put(`${plant}/.ghq/github.com/sample/repo/kanban/config.yaml`, 'title: not a ledger\n');
    await mkdir(`${tmp}/linked`);
    await symlink(ledger, `${tmp}/linked/kanban`);
    let pending = null;
    const { default: Board } = await load(`${HOST}/kanban-board`, {
      agents: () => [], terminals: () => [], panes: () => [], spaces: () => [], focused: () => null,
      readTextFile: async () => { throw new Error('the board read a file without the fixed script'); },
      watchFolder: async () => {}, run: () => {}, theme: () => ({}), props: () => ({}), closeOverlay: () => {},
      window: () => ({ platform: 'linux' }),
      exec: async (cmd, args, opts = {}) => {
        // The fixed scripts are what this looks at: a cell whose andon has no `issue board` (ADR-0059 acceptance 13).
        if (cmd === 'andon') return { code: 2, stdout: '', stderr: `andon: unknown command "${args[0]}"` };
        if (cmd === 'git') return String(opts.cwd).startsWith(`${plant}/.ghq/`) ? { code: 0, stdout: `${plant}/.ghq/github.com/sample/repo/.git\n`, stderr: '' } : { code: 128, stdout: '', stderr: 'not a git repository' };
        // The board climbs every folder above cwd. Above tmp is the real cell when TMPDIR is in a worktree,
        // so the fake machine has nothing there (as tests/lib/isolate.sh does for git).
        if (args.slice(3).some((a) => a.startsWith('/') && !`${a}/`.startsWith(`${tmp}/`))) return { code: 0, stdout: '', stderr: '' };
        const r = spawnSync(cmd, args, { cwd: opts.cwd, encoding: 'utf8', maxBuffer: 16 * 1024 * 1024 });
        return { code: r.status, stdout: r.stdout, stderr: r.stderr };
      },
    });
    const b = new Board();
    b.reset();
    await b.find(`${plant}/.ghq/github.com/sample/repo/src`, null);
    assert.equal(b.root, `${plant}/projects/sample-site`, 'version の無い kanban/ を越えて kanban を見つけていない');
    assert.equal(b.plant, plant);
    const viaLink = new Board();
    viaLink.reset();
    await viaLink.find(`${tmp}/linked`, null);
    assert.equal(viaLink.root, null, 'symlink の kanban/ を kanban とみなした');
    // The old path tasks/<id>/task.yaml is not read (ADR-0008 決めたこと 7).
    await put(`${ledger}/tasks/A-0009/task.yaml`, 'title: Old path\nstatus: todo\n');
    await put(`${ledger}/issues/A-0006/task.yaml`, 'title: Old file name\nstatus: todo\n');
    const started = Date.now();
    const { ledger: config, tasks } = await b.readLedger(b.root, null);
    const shown = JSON.stringify(tasks);
    assert.ok(Date.now() - started < 2000, '読むのに時間がかかった');
    assert.equal(config.chiefOfStaff, 't2');
    const byId = Object.fromEntries(tasks.map((t) => [t.id, t]));
    assert.equal(byId['A-0001'].title, 'Fine');
    assert.ok(!byId['A-0009'] && !byId['A-0006'], `古い path（tasks/・task.yaml）を読んだ: ${Object.keys(byId)}`);
    assert.match(String(byId['A-0002'].broken), /maxAliases/, 'alias の入れ子を読めない課題にしていない');
    assert.match(String(byId['A-0003'].broken), /symbolic link/, 'symlink の issue.yaml を読んだ');
    assert.match(String(byId['A-0004'].broken), /symbolic link/, 'symlink の課題のフォルダを読んだ');
    assert.match(String(byId['A-0005'].broken), /larger than/, '大きすぎる issue.yaml を読んだ');
    assert.ok(!shown.includes('SECRET-OUTSIDE') && !shown.includes('xxxxxxxxxx'), '拒んだファイルの中身が出た');
    b.where = { on: null };
    b.openTask(byId['A-0001'], { spawn: (fn) => (pending = fn({ notify: () => {} })), notify: () => {} });
    await pending;
    assert.equal(b.detail.report, '# Report\n\n');
    assert.match(String(b.detail.brief), /not shown: symbolic link/, 'symlink の brief.md を読んだ');
  } finally {
    await rm(tmp, { recursive: true, force: true });
  }
});

await check('kanban-board: 形式 2 の kanban は読まず、手で移す 1 行を出す（ADR-0008 決めたこと 7）', async () => {
  const tmp = await mkdtemp(path.join(os.tmpdir(), 'kanban-v2-'));
  try {
    await mkdir(`${tmp}/kanban/tasks/A-0001`, { recursive: true });
    await writeFile(`${tmp}/kanban/config.yaml`, 'version: 2\n');
    await writeFile(`${tmp}/kanban/tasks/A-0001/task.yaml`, 'title: Old\nstatus: todo\n');
    const { default: Board } = await load(`${HOST}/kanban-board`, {
      window: () => ({ platform: 'linux' }), readTextFile: async () => { throw new Error('read without the fixed script'); },
      exec: async (cmd, args, opts = {}) => {
        const r = spawnSync(cmd, args, { cwd: opts.cwd, encoding: 'utf8' });
        return { code: r.status, stdout: r.stdout, stderr: r.stderr };
      },
    });
    await assert.rejects(new Board().readLedger(tmp, null), /^Error: config\.yaml is format 2; move it by hand \(docs\/operate\.md\)$/);
  } finally {
    await rm(tmp, { recursive: true, force: true });
  }
});

await check('App の mod は課題を issue の名前で読み、古い名前（ラベル task・kanban/tasks・task.yaml）を読まない', async () => {
  for (const mod of ['andon', 'inbox', 'context-header', 'kanban-board']) {
    const src = await readFile(`${HOST}/${mod}/main.js`, 'utf8');
    assert.doesNotMatch(src, /labels\??\.task\b|\btask=/, `${mod} がラベル task を読む`);
    assert.doesNotMatch(src, /kanban[\/\\]+tasks|task\.yaml/, `${mod} が古い kanban の path を読む`);
  }
  for (const mod of ['andon', 'inbox', 'context-header']) {
    assert.match(await readFile(`${HOST}/${mod}/main.js`, 'utf8'), /labels\??\.issue\b/, `${mod} がラベル issue を読まない`);
  }
});

await check('inbox: Chief of Staff と Chief Engineer は役ごとに別のアイコンを選ぶ（ADR-0002 決めたこと 18）', async () => {
  const ns = await load(`${HOST}/inbox`, { machines: () => [], setAgentOrder: () => {}, nextCommand: () => null, shared: () => ({}), setShared: () => {} });
  const icons = ns.ROLE_ICON;
  assert.ok(icons, 'ROLE_ICON が読めない');
  assert.deepEqual(Object.keys(icons).sort(), ['chief-engineer', 'chief-of-staff']);
  assert.notEqual(icons['chief-of-staff'], icons['chief-engineer'], '役が同じアイコンを使っている');
  for (const file of Object.values(icons)) {
    const svgFile = await readFile(`${HOST}/inbox/${file.replace(/^mods\/inbox\//, '')}`, 'utf8');
    assert.match(svgFile, /stroke-width="1\.5"/, `${file} の stroke-width が 1.5 でない`);
  }
  assert.ok(new Set(await Promise.all(Object.values(icons).map((f) => readFile(`${HOST}/inbox/${f.replace(/^mods\/inbox\//, '')}`, 'utf8')))).size === 2, '2 つの svg の中身が同じ');
});

// The inbox against a fake API: its sections (ADR-0015 acceptance 1).
async function inbox(state, ui = NO_UI, theme = {}) {
  const store = {};
  const calls = { hc: 0, run: [] };
  const ns = await load(`${HOST}/inbox`, {
    agents: () => state.agents ?? [], terminals: () => state.terms ?? [], spaces: () => [], panes: () => [], machines: () => [],
    focused: () => null, theme: () => theme, setAgentOrder: () => {}, nextCommand: () => new Promise(() => {}),
    shared: (k) => store[k] ?? null, setShared: (k, v) => { store[k] = v; },
    run: (cmd, args) => calls.run.push([cmd, fromMod(args)]),
    hc: () => { calls.hc++; throw new Error('the inbox called hc'); },
    notify: () => { throw new Error('the inbox posted a notification'); },
  }, ui);
  const v = new ns.default();
  v.init({}, { focus_handle: () => ({ focus() {}, is_focused: () => false }), timer: { every() {}, after() {} }, spawn: () => {} });
  return { v, calls, store };
}

await check('inbox: 節は Needs you と Projects の 2 つ。担当は blocked のときだけ、役は常に出る（ADR-0015 決めたこと 1〜4）', async () => {
  const program = { name: 'Claude Code', key: 'claude' };
  const term = (address, status, labels, extra = {}) => ({ address, state: 'live', status, labels, program, turn: 1, ...extra });
  const state = { terms: [
    term('t1', 'idle', { project: 'sample-site', role: 'chief-of-staff' }),
    term('t2', 'idle', { project: 'sample-site', role: 'chief-engineer', issue: 'A-0002', title: 'Billing design' }),
    term('t3', 'blocked', { project: 'sample-site', issue: 'A-0003', title: 'Blocked' }),
    term('t4', 'done', { project: 'sample-site', issue: 'A-0004', title: 'Done' }),
    term('t5', 'working', { project: 'sample-site', issue: 'A-0005', title: 'Working' }),
    term('t6', 'idle', { project: 'sample-site', issue: 'A-0006', title: 'Idle' }, { turn: 9 }),
    term('t7', 'idle', { role: 'dispatcher' }),
    term('t8', 'error', { role: 'dispatcher' }),
    term('t9', 'working', { project: 'other-site', role: 'chief-of-staff' }),
    term('t10', 'idle', { project: 'other-site', role: 'chief-engineer', issue: 'B-0001' }),
    term('t11', 'idle', { project: 'other-site', role: 'chief-engineer', issue: 'B-0000' }),
  ], agents: [
    // A pane's agent with a paneless sub-agent that failed: the parent needs you, by peeking the sub-agent.
    { address: 't20', status: 'working', program, title: 'helper', space_name: 'sample' },
    // dispatcher in a pane.
    { address: 't7', status: 'idle', program, title: 'dispatcher', space_name: 'plant' },
    { address: 't8', status: 'idle', program, title: 'dispatcher', space_name: 'plant' },
  ] };
  state.terms.push(term('t20', 'working', {}), term('t21', 'error', {}, { parent: 't20' }));
  const { v, calls } = await inbox(state);
  let m = v.model();
  for (const k of ['done', 'working', 'idle', 'settled']) assert.ok(!(k in m), `m に ${k} がある`);
  const ids = (rows) => fromMod(rows.map((i) => i.address));
  assert.deepEqual(ids(m.projects), ['t9', 't11', 't10', 't1', 't2'], 'プロジェクトの名前順 → CoS → CE（タイトルの順）でない');
  assert.deepEqual(ids(m.needs).sort(), ['t20', 't3', 't8'].sort());
  assert.equal(m.needs.find((i) => i.address === 't20').peek, 't21', 'sub-agent の error で親を peek しない');
  for (const a of ['t4', 't5', 't6', 't7']) assert.ok(!ids(m.rows).includes(a), `${a} が出た`);
  assert.deepEqual(ids(m.rows), [...ids(m.needs), ...ids(m.projects)]);

  // The Chief of Staff: working stays in Projects, done (unseen) is a Reply, blocked needs you.
  state.terms[0].status = 'working';
  assert.ok(ids(v.model().projects).includes('t1'));
  state.terms[0].status = 'done';
  m = v.model();
  assert.equal(m.needs.find((i) => i.address === 't1')?.kind, 'Reply');
  assert.ok(!ids(m.projects).includes('t1'), '役の行が 2 つある');
  // Decision 7 (provisional): opening a paneless role's reply hides it for that turn.
  v.open(m.needs.find((i) => i.address === 't1'));
  assert.deepEqual(calls.run.at(-1), ['terminal.peek', { terminal: 't1' }]);
  assert.ok(ids(v.model().projects).includes('t1'), '開いたあとも Needs you にいる');
  state.terms[0].turn = 2;
  assert.ok(ids(v.model().needs).includes('t1'), 'turn が進んだのに Needs you に出ない');
  state.terms[0].status = 'blocked';
  assert.ok(ids(v.model().needs).includes('t1'));
  v.command('next', { notify() {} });
  assert.equal(calls.hc, 0, 'hc を呼んだ');
});

await check('inbox: settle とボードのダイアログが無い（mod.json・keys.json・main.js。ADR-0015 決めたこと 5・6）', async () => {
  const mod = JSON.parse(await readFile(`${HOST}/inbox/mod.json`, 'utf8'));
  assert.ok(!('overlay' in mod), 'mod.json に overlay がある');
  const keys = Object.values(JSON.parse(await readFile(`${HOST}/inbox/keys.json`, 'utf8')).global);
  for (const k of ['inbox.settle', 'mod.open:inbox']) assert.ok(!keys.includes(k), `keys.json に ${k} がある`);
  for (const k of ['inbox.next', 'inbox.focus']) assert.ok(keys.includes(k), `keys.json に ${k} が無い`);
  const src = await readFile(`${HOST}/inbox/main.js`, 'utf8');
  assert.doesNotMatch(src, /\bhc\(|settled|mod\.open", \{ name: "inbox"/, 'main.js に settle か hc かボードが残る');
  for (const doc of ['README.md', 'RECIPE.md']) {
    const text = await readFile(`${HOST}/inbox/${doc}`, 'utf8');
    assert.match(text, /\*\*Projects\*\*/, `${doc} に Projects の節が無い`);
    assert.doesNotMatch(text, /\*\*Done\*\*|\bSettled\b|^## The board|\| `d` \|/m, `${doc} に Done・棚・settle・ボードが残る`);
  }
});

// The logo's colors (docs/assets/logo/README.md): amber and red, each with its highlight.
const AMBER = '#F0A202', AMBER_HI = '#FFD36B', RED = '#D8453B', RED_HI = '#F29A92';
const THEME = { blocked: '#123456', foreground: '#202020', dim: '#808080', muted: '#606060', chrome: '#f0f0f0', accent: '#3366cc', working: '#2288aa', idle: '#999999',
  hover: '#e0e0e0', selected: '#dddddd' };
const colors = (root) => walk(root).flatMap((n) => [...args(n, 'bg'), ...args(n, 'text_color')].map((a) => a[0]));
const sampleProgram = { name: 'Claude Code', key: 'claude' };
const sampleTerm = (address, status, labels, extra = {}) => ({ address, state: 'live', status, labels, program: sampleProgram, turn: 1, ...extra });

await check('inbox: Needs you の灯りは、答えれば進む行（Permission・Question・Auth・種類なし・Reply）が琥珀、Failed が赤。テーマの blocked 色を使わない（ADR-0023 決めたこと 1）', async () => {
  const state = { terms: [
    sampleTerm('t1', 'done', { project: 'sample-site', role: 'chief-of-staff' }),
    sampleTerm('t2', 'blocked', { project: 'sample-site', issue: 'A-0002', title: 'Permission' }, { report: { kind: 'permission' } }),
    sampleTerm('t3', 'blocked', { project: 'sample-site', issue: 'A-0003', title: 'Question' }, { report: { kind: 'question' } }),
    sampleTerm('t4', 'blocked', { project: 'sample-site', issue: 'A-0004', title: 'Auth' }, { report: { kind: 'auth' } }),
    sampleTerm('t5', 'blocked', { project: 'sample-site', issue: 'A-0005', title: 'No kind' }),
    sampleTerm('t6', 'error', { project: 'sample-site', issue: 'A-0006', title: 'Failed' }),
    sampleTerm('t7', 'idle', { project: 'sample-site', role: 'chief-engineer', issue: 'A-0007', title: 'Design' }),
  ] };
  const { v } = await inbox(state, recordingUi(), THEME);
  const m = v.model();
  const kinds = Object.fromEntries(m.needs.map((i) => [i.address, i.kind]));
  assert.deepEqual(kinds, { t1: 'Reply', t2: 'Permission', t3: 'Question', t4: 'Auth', t5: null, t6: 'Failed' });
  for (const i of m.needs) {
    const fill = last(v.mark(THEME, i), 'bg');
    assert.equal(fill, i.address === 't6' ? RED : AMBER, `${i.address}（${i.kind}）の灯りの色`);
  }
  const tree = v.render({});
  assert.ok(!colors(tree).includes(THEME.blocked), 'テーマの blocked 色で塗った');
  assert.ok(colors(tree).includes(AMBER), 'Needs you の見出しに琥珀が無い');
  // A row that only lives in Projects is not lit.
  const projects = m.projects.map((i) => colors(v.mark(THEME, i))).flat();
  assert.ok(!projects.includes(AMBER) && !projects.includes(RED), 'Projects の行が灯った');
});

await check('inbox: 行燈の状態は Needs you から決まる。空なら消灯・答え待ちだけなら琥珀・Failed があれば赤。開いた役の返事では灯らない（ADR-0023 決めたこと 3）', async () => {
  const state = { terms: [sampleTerm('t1', 'idle', { project: 'sample-site', role: 'chief-of-staff' })] };
  const { v, store } = await inbox(state);
  const lantern = () => { const m = v.model(); return [store['inbox.lantern'] ?? null, m.needs.length]; };
  assert.deepEqual(lantern(), [null, 0], '呼ぶ行が無いのに灯った');
  state.terms[0].status = 'done';
  assert.deepEqual(lantern(), ['amber', 1], '役の返事で琥珀にならない');
  state.terms.push(sampleTerm('t2', 'error', { project: 'sample-site', issue: 'A-0002', title: 'Failed' }));
  assert.deepEqual(lantern(), ['red', 2], 'Failed があるのに赤でない');
  state.terms.pop();
  assert.deepEqual(lantern(), ['amber', 1]);
  // Opening a paneless role's reply is looking (ADR-0015 決めたこと 7): the inbox drops it, so does the lantern.
  v.open(v.model().needs[0]);
  assert.deepEqual(lantern(), [null, 0], '見た返事で灯ったまま');
  // A filter hides rows from the column, not from the lantern.
  state.terms[0].turn = 2;
  v.filter = 'nothing matches this';
  assert.deepEqual(lantern(), ['amber', 0], '絞り込みで行燈が消えた');
});

// The andon mod's copy that draws the top of the sidebar (props {brand: true}).
async function brand({ lit = null, px = 300 } = {}) {
  const store = { 'inbox.lantern': lit };
  const calls = [];
  const ns = await load(`${HOST}/andon`, {
    props: () => ({ brand: true }), theme: () => THEME, shared: (k) => store[k] ?? null, setShared: (k, val) => { store[k] = val; },
    layout: () => ({ id: 'root', children: [{ id: 'sidebar', size: { px } }] }), window: () => ({ platform: 'linux' }),
    run: (cmd, a) => calls.push([cmd, a]),
    terminals: () => { throw new Error('the brand read terminals'); }, panes: () => [], spaces: () => [],
  }, recordingUi());
  return { tree: new ns.default().render(), calls };
}

await check('andon（brand）: 一番上の行燈は琥珀・赤・消灯をロゴの色で灯し、色が変わるときだけ不透明度で移る。名前付けはしない（ADR-0023 決めたこと 2〜4）', async () => {
  const shown = (tree) => Object.fromEntries(['amber', 'red'].map((n) => [n, last(byId(tree, `lantern-${n}`), 'opacity')]));
  for (const [lit, want] of [[null, { amber: 0, red: 0 }], ['amber', { amber: 1, red: 0 }], ['red', { amber: 0, red: 1 }]]) {
    const { tree, calls } = await brand({ lit });
    assert.deepEqual(shown(tree), want, `${lit} の灯り方`);
    assert.equal(calls.length, 0, `名前付けの command を出した: ${JSON.stringify(calls)}`);
  }
  const { tree } = await brand({ lit: 'red' });
  for (const [n, lamp, hi] of [['amber', AMBER, AMBER_HI], ['red', RED, RED_HI]]) {
    const light = byId(tree, `lantern-${n}`);
    assert.deepEqual(colors(light), [lamp, hi], `${n} の窓の色`);
    const [prop, policy] = args(light, 'transition')[0] ?? [];
    assert.equal(prop, 'opacity', `${n} が不透明度で移らない`);
    assert.ok(policy.duration >= 300, `${n} の移り変わりが速すぎる`);
    assert.equal(args(light, 'loop').length + args(light, 'frames').length, 0, `${n} が明滅する`);
  }
  const text = walk(tree).flatMap((n) => args(n, 'child').map((a) => a[0])).filter((c) => typeof c === 'string');
  assert.ok(text.includes('Andon') && !text.includes('Herdr'), `記号の横の字: ${text}`);
  assert.ok(!walk(tree).some((n) => n.kind === 'image'), 'Herdr のロゴの絵が残る');
  for (const id of ['search', 'sidebar-toggle']) assert.ok(byId(tree, id), `${id} のボタンが無い`);
  assert.ok(!colors(tree).includes(THEME.blocked), 'テーマの blocked 色で塗った');
  // A folded sidebar (the rail) has no lantern; the button to unfold it stays（ADR-0023 決めたこと 6）.
  const rail = (await brand({ lit: 'red', px: 44 })).tree;
  assert.ok(!byId(rail, 'lantern') && byId(rail, 'sidebar-toggle'), '畳んだ列に行燈が出たか、開くボタンが無い');
  for (const file of ['lantern-frame.svg', 'lantern-window.svg', 'lantern-glow.svg']) await readFile(`${HOST}/andon/${file}`, 'utf8');
});

await check('inbox と andon（brand）は描き直しのタイマーを足していない（移り変わりは App の transition。ADR-0023 決めたこと 4）', async () => {
  for (const f of ['andon/main.js', 'andon/brand.js']) assert.doesNotMatch(await readFile(`${HOST}/${f}`, 'utf8'), /\btimer\b/, `${f} にタイマーがある`);
  const timers = (await readFile(`${HOST}/inbox/main.js`, 'utf8')).match(/timer\.\w+\(/g) ?? [];
  assert.deepEqual(timers, ['timer.every('], `inbox のタイマー: ${timers}`);
});

await check('レイアウト andon: brand の block は andon mod（props brand）を指し、根に theme・colors が無く、名前付けとフッターが残る（ADR-0023 受け入れ条件 1）', async () => {
  const layout = JSON.parse(await readFile(`${HOST}/layouts/andon.json`, 'utf8'));
  const blocks = [];
  const walkLayout = (n) => { if (n.type === 'block') blocks.push(n); (n.children ?? []).forEach(walkLayout); };
  walkLayout(layout);
  const find = (id) => blocks.find((b) => b.id === id);
  assert.deepEqual(find('brand')?.content, { mod: 'andon', props: { brand: true } });
  assert.ok(!('theme' in layout) && !('colors' in layout), '根に theme か colors がある');
  assert.deepEqual(find('andon-names')?.content, { mod: 'andon' });
  assert.deepEqual(find('sidebar-footer')?.content, { mod: 'workspace-chrome', props: { footer: true } });
  // Herdr App 0.1.19's look has no status row; the andon layout doesn't keep one either.
  assert.ok(!blocks.some((b) => b.content?.mod === 'workspace-status'), 'workspace-status の行が残っている');
  assert.ok(!blocks.some((b) => b.id === 'status'), 'id status の block が残っている');
  const picture = await readFile(`${HOST}/layouts/andon.svg`, 'utf8');
  for (const word of ['Needs you', 'Projects', 'Andon']) assert.ok(picture.includes(`>${word}`), `見本の絵に ${word} が無い`);
  for (const word of ['Focus', 'Done', 'Working', 'Settled']) assert.ok(!picture.includes(`>${word}`), `見本の絵に古い ${word} が残る`);
});

await check('kanban-board: 1 回の読みで出す量に上限がある（固定 script）', async () => {
  const tmp = await mkdtemp(path.join(os.tmpdir(), 'kanban-total-'));
  try {
    const ns = await load(`${HOST}/kanban-board`, { exec: async () => ({}), readTextFile: async () => null, window: () => ({}) });
    const script = ns.LIST_ISSUES;
    assert.ok(script, 'LIST_ISSUES が読めない');
    for (let i = 1; i <= 20; i++) {
      await mkdir(`${tmp}/kanban/issues/A-${String(i).padStart(4, '0')}`, { recursive: true });
      await writeFile(`${tmp}/kanban/issues/A-${String(i).padStart(4, '0')}/issue.yaml`, `note: ${'y'.repeat(250 * 1024)}\n`);
    }
    const r = spawnSync('sh', ['-c', script, 'kanban-board', tmp, String(256 * 1024), String(4 * 1024 * 1024)], { encoding: 'utf8', maxBuffer: 16 * 1024 * 1024 });
    assert.equal(r.status, 0, r.stderr);
    assert.ok(r.stdout.length <= 4 * 1024 * 1024 + 4096, `出力が ${r.stdout.length} バイト`);
    assert.match(r.stdout, /\x1fover \d+ bytes in all/);
  } finally {
    await rm(tmp, { recursive: true, force: true });
  }
});

await check('files-plus: 自分で読むもの（画像・図・Markdown の画像行）は、途中のフォルダかファイルが symlink なら拒み、確かめと読みの間に symlink へ差し替えられても指す先を読まない（固定 script を本物の sh で）', async () => {
  const tmp = await mkdtemp(path.join(os.tmpdir(), 'files-plus-'));
  try {
    const { openSh } = await load(`${HOST}/files-plus`, {
      spaces: () => [], panes: () => [], focused: () => null, settings: () => ({}), appHome: () => tmp,
    });
    assert.ok(openSh);
    const make = async () => {
      await rm(`${tmp}/repo`, { recursive: true, force: true });
      await mkdir(`${tmp}/repo/docs/deep`, { recursive: true });
      await writeFile(`${tmp}/repo/docs/deep/shot.png`, 'PNG');
      await symlink(`${tmp}/outside/deep/shot.png`, `${tmp}/repo/docs/link.png`);
      await symlink(`${tmp}/outside`, `${tmp}/repo/img`);
    };
    await mkdir(`${tmp}/outside/deep`, { recursive: true });
    await writeFile(`${tmp}/outside/deep/shot.png`, 'SECRET');
    await symlink(`${tmp}/repo`, `${tmp}/root`);
    await make();
    const run = (parts, env = {}, root = 'repo') => spawnSync('sh', ['-c', openSh('cat <&3'), 'files-plus', `${tmp}/${root}`, ...parts], { encoding: 'utf8', timeout: 5000, env: { ...process.env, ...env } });
    const refused = (r, name, why) => {
      assert.ok(r.status !== 0 && !r.stdout.includes('SECRET'), `${name}: ${r.status} ${r.stdout}`);
      assert.equal(r.stderr.trim(), why, name);
    };
    const linked = (r, name) => refused(r, name, 'is or goes through a symbolic link: not read');
    assert.equal(run(['docs', 'deep', 'shot.png']).stdout, 'PNG');
    assert.equal(run(['docs', 'deep', 'shot.png'], {}, 'root').stdout, 'PNG');
    linked(run(['docs', 'link.png']), 'docs/link.png');
    linked(run(['img', 'deep', 'shot.png']), 'img');
    // A stat that swaps the place for a link to the outside right after it was looked at, once per run.
    const real = spawnSync('sh', ['-c', 'command -v stat'], { encoding: 'utf8' }).stdout.trim();
    await mkdir(`${tmp}/bin`);
    await writeFile(`${tmp}/bin/stat`, `#!/bin/sh\n${real} "$@"; code=$?\n` +
      'for a in "$@"; do :; done\nif [ "$a" = "$SWAP_AT" ] && [ ! -e "$SWAP.was" ]; then mv "$SWAP" "$SWAP.was" && ln -s "$SWAP_TO" "$SWAP"; fi\nexit $code\n', { mode: 0o755 });
    for (const [at, place, to] of [['./docs', 'docs', 'outside'], ['./deep', 'docs/deep', 'outside/deep'], ['./shot.png', 'docs/deep/shot.png', 'outside/deep/shot.png']]) {
      await make();
      refused(run(['docs', 'deep', 'shot.png'], { PATH: `${tmp}/bin:${process.env.PATH}`, SWAP_AT: at, SWAP: `${tmp}/repo/${place}`, SWAP_TO: `${tmp}/${to}` }), place, 'Changed while it was opened: not read');
      assert.ok(spawnSync('test', ['-L', `${tmp}/repo/${place}`]).status === 0, `${place} wasn't swapped`);
    }
    // macOS's stat has no -c: -f takes the format, and no file means what stdin is.
    await make();
    await mkdir(`${tmp}/mac`);
    await writeFile(`${tmp}/mac/stat`, `#!/bin/sh\n[ "$1" = -f ] || { echo "stat: illegal option -- c" >&2; exit 1; }\n` +
      `f=$(printf %s "$2" | sed 's/%z/%s/; s/%m/%Y/'); shift 2; [ "$1" != -- ] || shift\n` +
      `if [ $# -eq 0 ]; then exec ${real} -L -c "$f" /dev/stdin; fi\nexec ${real} -c "$f" -- "$@"\n`, { mode: 0o755 });
    const mac = { PATH: `${tmp}/mac:${process.env.PATH}` };
    assert.equal(run(['docs', 'deep', 'shot.png'], mac).stdout, 'PNG', 'macOS');
    linked(run(['docs', 'link.png'], mac), 'macOS docs/link.png');
    linked(run(['img', 'deep', 'shot.png'], mac), 'macOS img');
    // The size and time are read with it too, so a picture and a diagram show.
    await writeFile(`${tmp}/repo/docs/shot.png`, 'PNG');
    await writeFile(`${tmp}/repo/docs/flow.mmd`, 'graph TD\n  A --> B');
    await writeFile(`${tmp}/repo/docs/page.html`, '<p>x</p>');
    const was = process.env.PATH;
    try {
      process.env.PATH = mac.PATH;
      const { picture, bytes, diagram } = await preview({ here: { active: true, cwd: `${tmp}/repo` } }, { real: true });
      assert.equal(picture.error, null, 'macOS picture');
      assert.equal(bytes, 'PNG', 'macOS picture');
      assert.equal(diagram.error, null, 'macOS diagram');
      assert.ok(diagram.got?.path, 'macOS diagram');
    } finally { process.env.PATH = was; }
  } finally {
    await rm(tmp, { recursive: true, force: true });
  }
});

await check('files-plus: 大きさを読んだあと写す前に、ファイルかフォルダが外を指す symlink に替わっても、指す先を cache に写さない', async () => {
  const tmp = await mkdtemp(path.join(os.tmpdir(), 'files-plus-link-'));
  try {
    await mkdir(`${tmp}/outside`);
    await writeFile(`${tmp}/outside/shot.png`, 'KEY');
    for (const opts of [{}, { on: 'box1' }, { platform: 'windows', wsl: 'Ubuntu' }]) {
      for (const [place, to] of [['docs/shot.png', 'outside/shot.png'], ['docs', 'outside']]) {
        await rm(`${tmp}/r`, { recursive: true, force: true });
        await mkdir(`${tmp}/r/docs`, { recursive: true });
        await writeFile(`${tmp}/r/docs/shot.png`, 'PNG');
        const swap = (file) => { if (file.endsWith('shot.png')) spawnSync('sh', ['-c', 'mv "$1" "$1.was" && ln -s "$2" "$1"', 'x', `${tmp}/r/${place}`, `${tmp}/${to}`]); };
        const { picture, bytes, left } = await preview({ ...opts, here: { active: true, cwd: `${tmp}/r` } }, { real: true, afterStat: swap });
        const name = `${JSON.stringify(opts)} ${place}`;
        assert.equal(bytes, null, name);
        assert.equal(picture.error, 'docs/shot.png is or goes through a symbolic link: not read', name);
        assert.deepEqual(left, [], name);
      }
    }
  } finally { await rm(tmp, { recursive: true, force: true }); }
});

// files-plus against a fake exec: the parts of Herdr's files mod it carries are the current App's
// (herdr-app 0.1.21): one shared git scan, paused while the window is in the back, and folders on
// remote Windows machines listed with PowerShell when sh isn't there.
// `home`, `fsMod`, `readTextFile` and `answer` (asked first; undefined falls through) serve the previews.
async function filesPane({ on = null, noSh = false, here = { active: true }, ui = NO_UI, bare = false, platform = 'linux', wsl = false,
  home = '/nowhere', fsMod = {}, readTextFile = null, answer = () => undefined, globals = {} } = {}) {
  const calls = [];
  const ns = await load(`${HOST}/files-plus`, {
    spaces: () => [{ id: 's1', active: true, machine: on, folder: here.cwd ?? '/r' }], panes: () => [{ pane: 'p1', cwd: here.cwd ?? '/r' }],
    focused: () => ({ pane: 'p1' }), theme: () => THEME, settings: () => ({ font_family: 'mono', font_size: 12, ...(wsl ? { wsl } : {}) }),
    window: () => ({ platform, active: here.active }), props: () => (bare ? { bare: true } : null), appHome: () => home,
    watchFolder: () => Object.assign(new Promise(() => {}), { cancel() {} }), readTextFile: async (...a) => readTextFile?.(...a) ?? null,
    exec: async (cmd, a, opts = {}) => {
      calls.push([cmd, fromMod(a), opts.on ?? null, opts.cwd ?? null]);
      if (cmd === 'sh' && noSh && opts.on) throw new Error('cannot start sh: program not found');
      const said = await answer(cmd, fromMod(a), opts);
      if (said !== undefined) return said;
      if (cmd === 'sh') {
        return { code: 0, stdout: 'd\0docs\0f\0a.txt\0', stderr: '' };
      }
      if (cmd === 'powershell') return { code: 0, stdout: JSON.stringify([{ name: 'docs', dir: true }, { name: 'a.txt', dir: false }]), stderr: '' };
      if (cmd === 'git' && a[0] === 'rev-parse') return { code: 0, stdout: `${opts.cwd}\n`, stderr: '' };
      if (cmd === 'git') return { code: 0, stdout: ' M a.txt\0', stderr: '' };
      return { code: 1, stdout: '', stderr: `unexpected ${cmd}` };
    },
  }, ui, globals, fsMod);
  const timers = [];
  const cx = { notify() {}, timer: { every: (ms) => timers.push(ms), after() {} }, sleep: (ms) => new Promise((r) => setTimeout(r, ms)),
    spawn(fn) { const task = { done: false, is_done: () => task.done }; fn(cx).finally(() => { task.done = true; }); return task; } };
  const settle = async (...views) => {
    for (let i = 0; i < 200 && views.some((v) => v.loading); i++) await new Promise((r) => setTimeout(r, 10));
    assert.ok(views.every((v) => !v.loading), '一覧を読み終えない');
  };
  const start = () => { const v = new ns.default(); v.init({}, cx); return v; };
  const open = async () => { const v = start(); await settle(v); return v; };
  return { calls, cx, timers, start, settle, open, statuses: () => calls.filter(([c, a]) => c === 'git' && a.includes('status')) };
}

await check('files-plus: 別のマシンが Windows で sh が無ければ、フォルダの一覧をそのマシンの PowerShell で読む（App 0.1.18 の直し）', async () => {
  const { calls, open } = await filesPane({ on: 'win1', noSh: true });
  const v = await open();
  assert.equal(v.error, null, `一覧が誤りになった: ${v.error}`);
  assert.deepEqual(fromMod(v.entries.get('')).map((e) => e.name), ['docs', 'a.txt']);
  const ps = calls.filter(([c]) => c === 'powershell');
  assert.equal(ps.length, 1, 'PowerShell で読み直さない');
  assert.equal(ps[0][2], 'win1', 'PowerShell をそのマシンで打たない');
  assert.match(ps[0][1].at(-1), /\[Console\]::OutputEncoding.*'\/r'$/s);
  // The case the fallback must not hide: sh is there, so PowerShell is never asked.
  const linux = await filesPane({ on: 'box1' });
  await linux.open();
  assert.ok(!linux.calls.some(([c]) => c === 'powershell'), 'sh のあるマシンで PowerShell を打った');
});

await check('files-plus: App が Windows でも端末を WSL で動かす設定なら、手元のフォルダを sh で読む。設定が無ければ PowerShell で読む（App 0.1.19 の直し）', async () => {
  const inWsl = await filesPane({ platform: 'windows', wsl: 'Ubuntu' });
  const v = await inWsl.open();
  assert.equal(v.error, null, `一覧が誤りになった: ${v.error}`);
  assert.ok(inWsl.calls.some(([c]) => c === 'sh'), 'WSL の設定で sh を打たない');
  assert.ok(!inWsl.calls.some(([c]) => c === 'powershell'), 'WSL の設定で PowerShell を打った');
  const plain = await filesPane({ platform: 'windows' });
  await plain.open();
  assert.ok(plain.calls.some(([c, , where]) => c === 'powershell' && where === null), '設定の無い Windows で PowerShell を打たない');
  assert.ok(!plain.calls.some(([c]) => c === 'sh'), '設定の無い Windows で sh を打った');
});

// files-plus's own reads (the symbolic-link check, size and time, the bytes) choose sh or PowerShell as
// Herdr's listing does: PowerShell here on Windows unless the terminals run in WSL (exec then runs in
// the distribution, where sh is and PowerShell isn't), and on another machine without sh. The bytes
// come back as base64 and are decoded here; real sh decodes them in the cache folder given as cwd
// (in WSL, exec turns that Windows folder into the distribution's path).
// `opener` answers the system's opener (default: exit 1, as explorer.exe does when it opened the file),
// `decode` the decoding of the base64 here (default: real sh; PowerShell's WriteAllBytes is ok),
// `hidden` makes Get-Item without -Force miss the file, as Windows does for a hidden one, and
// `real` runs files-plus's own sh scripts with real sh (in `opts.here.cwd`), for FIFOs and empty files.
// `afterStat` runs after the size and time were read with real sh (to swap the file before it is read),
// `copy` is what PowerShell's copy here answers, and `b64` is what the fake base64 prints.
// `bin` is a folder put first in the PATH of real sh, and `printed` gets each script real sh ran and what it answered.
// `stopped` in what it returns counts the runs of real sh ended by the time limit: one that waits on a FIFO never returns.
async function preview(opts, { fail = null, info = '3 1700000000\n', opener = null, decode = null, hidden = false, real = false, afterStat = null, copy = null, bin = null, printed = null,
  b64 = `${Buffer.from('PNG').toString('base64')}\n` } = {}) {
  const home = await mkdtemp(path.join(os.tmpdir(), 'files-plus-home-'));
  let stopped = 0;
  const fsMod = { mkdir, readdir, writeFile, unlink, exists: (p) => access(p).then(() => true, () => false) };
  const answer = (cmd, a, o) => {
    const ok = (stdout) => ({ code: 0, stdout, stderr: '' });
    if (fail && cmd === 'sh' && o.on && !a[1].startsWith('n=0;')) throw new Error(fail);
    const script = cmd === 'sh' ? a[1] : cmd === 'powershell' ? a.at(-1) : [cmd, ...a].join(' ');
    if (decode && (a[1] === 'base64 -d "$1" > "$2"' || (cmd === 'powershell' && script.includes('WriteAllBytes')))) return decode(cmd, a, o);
    if (cmd === 'sh' && (real || a[1] === 'base64 -d "$1" > "$2"')) {
      const env = bin ? { ...process.env, PATH: `${bin}:${process.env.PATH}` } : process.env;
      const r = spawnSync('sh', a, { cwd: o.cwd ?? undefined, encoding: 'utf8', timeout: 5000, maxBuffer: 8 * 1024 * 1024, env });
      if (r.error?.code === 'ETIMEDOUT') stopped++;
      printed?.(a[1], r);
      if (afterStat && a[1].includes('%s %Y')) afterStat(a.slice(3).join('/'));
      return { code: r.status, stdout: r.stdout, stderr: r.stderr };
    }
    if (hidden && /Get-Item -LiteralPath \$p /.test(script) && !/Get-Item -LiteralPath \$p -Force /.test(script)) {
      return { code: 1, stdout: '', stderr: "Get-Item : Could not find item C:\\r\\docs\\shot.png.\n" };
    }
    // Each of files-plus's own reads checks for links in the same script, so each is told by what it reads.
    if (/%s %Y|LastWriteTimeUtc/.test(script)) return ok(info);
    if (/base64 <&3|ToBase64String/.test(script)) return ok(b64);
    if (/cat <&3|ReadToEnd/.test(script)) return ok('graph TD\n  A --> B');
    if (copy && script.includes('CopyTo($o)')) return copy;
    if (/CopyTo\(\$o\)|WriteAllBytes/.test(script)) return ok('');
    if (/echo ok|'ok'/.test(script)) return ok('ok\n');
    if (['explorer.exe', 'xdg-open', 'open'].includes(cmd)) return opener ? opener(cmd, a) : { code: 1, stdout: '', stderr: '' };
    return undefined;
  };
  const pane = await filesPane({ ...opts, home, fsMod, answer });
  const v = await pane.open();
  const shown = async (file, key) => {
    v.show(file, pane.cx);
    for (let i = 0; i < 300 && !v[key] && !v.fileError; i++) await new Promise((r) => setTimeout(r, 10));
    return { got: v[key], error: v.fileError };
  };
  const ticks = async (n = 5) => { for (let i = 0; i < n; i++) await new Promise((r) => setTimeout(r, 10)); };
  try {
    const picture = await shown('docs/shot.png', 'picture');
    const bytes = picture.got ? await readFile(`${home}/${picture.got}`, 'utf8').catch(() => null) : null;
    // What the picture left in the cache: the copy, and nothing else (no .b64, no failed copy).
    const left = (await readdir(`${home}/cache/files-plus`).catch(() => [])).sort();
    const diagram = await shown('docs/flow.mmd', 'diagram');
    // Open in browser on a page: the path handed to the system's opener.
    v.show('docs/page.html', pane.cx);
    v.openInBrowser(pane.cx);
    const opener = () => pane.calls.find(([c]) => ['explorer.exe', 'xdg-open', 'open'].includes(c));
    for (let i = 0; i < 300 && !opener() && !v.browserError; i++) await new Promise((r) => setTimeout(r, 10));
    const opened = opener()?.[1][0] ?? `error: ${v.browserError}`;
    await ticks();
    const pageError = v.browserError;
    // A web link clicked in a Markdown file: its error shows in the rendered view.
    v.show(null); v.file = 'docs/notes.md'; v.markdown = { path: 'docs/notes.md', text: '', room: 300, blocks: [] };
    const openers = () => pane.calls.filter(([c]) => ['explorer.exe', 'xdg-open', 'open'].includes(c)).length, before = openers();
    v.followLink('https://example.com/a', pane.cx);
    for (let i = 0; i < 300 && openers() === before; i++) await new Promise((r) => setTimeout(r, 10));
    await ticks();
    const linkError = v.browserError;
    const drawn = opts.ui ? v.render(pane.cx) : null;
    const linkShown = drawn && byId(drawn, 'files-link-error') ? walk(byId(drawn, 'files-link-error')).flatMap((n) => args(n, 'child').map((x) => x[0])).filter((x) => typeof x === 'string') : [];
    const own = pane.calls.filter(([c, a]) => !(c === 'sh' && a[1].startsWith('n=0;')) && c !== 'git' && !(c === 'powershell' && a.at(-1).includes('Get-ChildItem')));
    return { stopped, picture, bytes, left, diagram, opened, pageError, linkError, linkShown, own: own.filter(([c]) => !['explorer.exe', 'xdg-open', 'open'].includes(c)), cache: `${home}/cache/files-plus` };
  } finally { await rm(home, { recursive: true, force: true }); }
}

await check('files-plus: 画像と図は、別のマシンが Windows で sh が無ければそのマシンの PowerShell で読み、手元で base64 を戻す', async () => {
  const { picture, bytes, diagram, own, cache } = await preview({ on: 'win1', noSh: true });
  assert.equal(picture.error, null, `画像が誤りになった: ${picture.error}`);
  assert.match(picture.got, /^cache\/files-plus\/\d+-[0-9a-f]{7,}-[0-9a-f]{8}\.png$/);
  assert.equal(bytes, 'PNG', '画像の bytes が cache に届かない');
  assert.equal(diagram.error, null, `図が誤りになった: ${diagram.error}`);
  assert.ok(diagram.got?.path, '図を描かない');
  const remote = own.filter(([, , where]) => where === 'win1');
  assert.ok(remote.every(([c]) => c === 'sh' || c === 'powershell'), `別のマシンで sh と PowerShell のほかを打った: ${remote.map(([c]) => c)}`);
  const ps = remote.filter(([c]) => c === 'powershell').map(([, a]) => a.at(-1));
  assert.ok(ps.length && ps.every((s) => s.includes('ReparsePoint')), '読みと同じ PowerShell の中で symlink を確かめない');
  // PowerShell isn't here to run it, so the order is read: look, open, look again while it is open, then read.
  assert.ok(ps.every((s) => /\$i = & \$look; \$f = \[IO\.File\]::Open\([^)]*\); try \{ \$i = & \$look; /.test(s)), '開いたまま確かめ直してから読まない');
  assert.equal(ps.filter((s) => s.includes('LastWriteTimeUtc')).length, 3, '大きさと時刻を PowerShell で3回打たない');
  assert.equal(ps.filter((s) => s.includes('ToBase64String')).length, 2, 'bytes を PowerShell で読まない（画像と開くページ）');
  assert.ok(ps.every((s) => s.includes("'/r")), 'PowerShell にファイルの場所を渡さない');
  const decode = own.filter(([c, a, where]) => c === 'sh' && where === null && a[1].startsWith('base64 -d'));
  assert.equal(decode.length, 2, 'base64 を手元の sh で戻さない（画像と開くページ）');
  assert.equal(decode[0][3], cache, 'base64 を cache のフォルダで戻さない');
  assert.deepEqual(decode[0][1].slice(3).map((n) => n.replace(/^\d+-[0-9a-f]{7,}-/, '')), [`${picture.got.split('-').pop()}.b64`, picture.got.split('-').pop()], 'base64 を cache の中の名前で渡さない');
  assert.ok(!own.some(([c, , where]) => c === 'powershell' && where === null), '手元（Linux）で PowerShell を打った');
});

await check('files-plus: 端末を WSL で動かす Windows の App では、画像と図を sh で読み、手元の base64 も cache のフォルダを cwd にした sh で戻す（PowerShell を打たない）', async () => {
  for (const on of [null, 'box1']) {
    const { picture, bytes, diagram, opened, own, cache } = await preview({ platform: 'windows', wsl: 'Ubuntu', on });
    assert.equal(picture.error, null, `${on ?? '手元'}: 画像が誤りになった: ${picture.error}`);
    assert.equal(bytes, 'PNG', `${on ?? '手元'}: 画像の bytes が cache に届かない`);
    assert.equal(diagram.error, null, `${on ?? '手元'}: 図が誤りになった: ${diagram.error}`);
    assert.ok(diagram.got?.path, `${on ?? '手元'}: 図を描かない`);
    assert.ok(!own.some(([c]) => c === 'powershell'), `${on ?? '手元'}: WSL の設定で PowerShell を打った`);
    assert.ok(own.every(([c]) => c === 'sh'), `${on ?? '手元'}: sh のほかを打った: ${own.map(([c]) => c)}`);
    for (const word of ['[ ! -L', '%s %Y', 'base64 <&3', 'cat <&3']) {
      assert.ok(own.some(([, a, where]) => a[1].includes(word) && where === on), `${on ?? '手元'}: ${word} をファイルのあるマシンで打たない`);
    }
    const decode = own.filter(([, a]) => a[1].startsWith('base64 -d'));
    assert.equal(decode.length, 2, '画像と写したページの2回、base64 を戻さない');
    assert.ok(decode.every(([, , where, cwd]) => where === null && cwd === cache), 'base64 を手元の cache のフォルダで戻さない');
    assert.ok(decode.every(([, a]) => a.slice(3).every((n) => /^\d+-[0-9a-f]{7,}-[0-9a-f]{8}\.\w+(\.b64)?$/.test(n))), 'base64 を cache の中の名前でなく渡した');
    // Windows opens the page: a copy in the app home, not the distribution's path.
    assert.ok(opened.startsWith(`${cache.replace(/\//g, '\\')}\\`) && opened.endsWith('.html'), `${on ?? '手元'}: 写しでないものを開いた: ${opened}`);
  }
});

await check('files-plus: 設定の無い Windows では画像と図を手元の PowerShell で読んで写し、sh を打たない。Linux では PowerShell を打たない', async () => {
  const win = await preview({ platform: 'windows' });
  assert.equal(win.picture.error, null, `画像が誤りになった: ${win.picture.error}`);
  assert.equal(win.diagram.error, null, `図が誤りになった: ${win.diagram.error}`);
  assert.ok(!win.own.some(([c]) => c === 'sh'), '設定の無い Windows で sh を打った');
  assert.ok(win.own.some(([c, a, where]) => c === 'powershell' && where === null && a.at(-1).includes('CopyTo($o)')), '開いたファイルを PowerShell で写さない');
  assert.equal(win.opened, '\\r\\docs\\page.html', '設定の無い Windows で手元のページそのものを開かない');
  // A copy that fails here names the file.
  const link = 'is or goes through a symbolic link: not read';
  for (const [stderr, want] of [[`${link}\r\n`, `docs/shot.png ${link}`], ['Not a regular file: not read\r\n', 'docs/shot.png: Not a regular file: not read'],
    ['', 'docs/shot.png: Cannot copy this file']]) {
    const { picture, left } = await preview({ platform: 'windows' }, { copy: { code: 1, stdout: '', stderr } });
    assert.equal(picture.error, want);
    assert.deepEqual(left, []);
  }
  // The usual pair: the App on Windows, the files on a Linux machine. Reads there with sh, decoding here with PowerShell.
  const box = await preview({ platform: 'windows', on: 'box1' });
  assert.equal(box.picture.error, null, `別のマシンの画像が誤りになった: ${box.picture.error}`);
  assert.equal(box.diagram.error, null, `別のマシンの図が誤りになった: ${box.diagram.error}`);
  for (const word of ['[ ! -L', '%s %Y', 'base64 <&3', 'cat <&3']) {
    assert.ok(box.own.some(([c, a, where]) => c === 'sh' && a[1].includes(word) && where === 'box1'), `${word} を別のマシンの sh で打たない`);
  }
  assert.ok(!box.own.some(([c, , where]) => c === 'powershell' && where === 'box1'), 'sh のある別のマシンで PowerShell を打った');
  assert.ok(!box.own.some(([c, , where]) => c === 'sh' && where === null), '設定の無い Windows の手元で sh を打った');
  assert.equal(box.own.filter(([c, a, where]) => c === 'powershell' && where === null && a.at(-1).includes('WriteAllBytes')).length, 2, '画像と写したページの base64 を手元の PowerShell で戻さない');
  const linux = await preview({});
  assert.equal(linux.bytes, 'PNG', 'Linux で画像の bytes が cache に届かない');
  assert.equal(linux.diagram.error, null, `Linux で図が誤りになった: ${linux.diagram.error}`);
  assert.ok(!linux.own.some(([c]) => c === 'powershell'), 'Linux で PowerShell を打った');
});

await check('files-plus: 別のマシンの sh が「sh が無い」のほかの理由で起動しないときは、PowerShell に回さず誤りにする', async () => {
  // The fake's Error comes from another realm, so the panel shows its own words, not the reason.
  for (const fail of ['machine box1 is unreachable', 'machine box1 not found', 'cannot start sh: permission denied']) {
    const { picture, diagram, own } = await preview({ on: 'box1' }, { fail });
    assert.ok(!picture.got && picture.error, `${fail}: 画像を誤りにしない`);
    assert.ok(!diagram.got && diagram.error, `${fail}: 図を誤りにしない`);
    assert.ok(!own.some(([c]) => c === 'powershell'), `${fail}: PowerShell に回した`);
  }
});

await check('files-plus: 大きさと時刻を数として読めない出力（PowerShell のフォルダの Length が無い・空）は、大きさを取り違えずに読めないと出す', async () => {
  for (const [opts, info] of [[{ on: 'win1', noSh: true }, ' 638000000000000000\n'], [{ platform: 'windows' }, ''], [{}, 'x y\n']]) {
    const { picture, diagram } = await preview(opts, { info });
    assert.equal(picture.error, 'Cannot read this file', `${JSON.stringify(opts)} ${JSON.stringify(info)}: 画像の誤りが ${picture.error}`);
    assert.equal(diagram.error, 'Cannot read this file', `${JSON.stringify(opts)} ${JSON.stringify(info)}: 図の誤りが ${diagram.error}`);
  }
});

await check('files-plus: システムの開くもの（explorer.exe・open・xdg-open）が起動しないか失敗したら、ページの Open in browser と Markdown の web リンクの誤りをパネルに出す。explorer.exe の終了コード 1 は、stderr が空なら開けたと読む', async () => {
  const cases = [
    // With the terminals in WSL, explorer.exe runs through WSL's interop: off, it doesn't start; broken, it says so on stderr.
    [{ platform: 'windows', wsl: 'Ubuntu' }, () => { throw new Error('cannot start explorer.exe: program not found'); }, /^Cannot start explorer\.exe: .*program not found/],
    [{ platform: 'windows', wsl: 'Ubuntu' }, () => ({ code: 1, stdout: '', stderr: '<3>WSL (12) ERROR: UtilAcceptVsock:250: accept4 failed 110\n' }), /UtilAcceptVsock/],
    [{ platform: 'windows', wsl: 'Ubuntu' }, () => ({ code: 255, stdout: '', stderr: '' }), /^explorer\.exe failed \(exit 255\)$/],
    [{ platform: 'windows' }, () => ({ code: 2, stdout: '', stderr: '' }), /^explorer\.exe failed \(exit 2\)$/],
    [{}, () => ({ code: 3, stdout: '', stderr: '' }), /^xdg-open failed \(exit 3\)$/],
    // Only explorer.exe exits 1 when it opened: 1 from the others is a failure.
    [{}, () => ({ code: 1, stdout: '', stderr: '' }), /^xdg-open failed \(exit 1\)$/],
    [{ platform: 'macos' }, () => ({ code: 1, stdout: '', stderr: '' }), /^open failed \(exit 1\)$/],
    [{}, () => ({ code: 4, stdout: '', stderr: 'xdg-open: no method available for opening\n' }), /^xdg-open: no method available/],
    [{ platform: 'macos' }, () => { throw new Error('cannot start open: program not found'); }, /^Cannot start open: /],
    [{ platform: 'windows', wsl: 'Ubuntu' }, () => ({ code: 1, stdout: '', stderr: '' }), null],
    [{ platform: 'windows' }, () => ({ code: 0, stdout: '', stderr: '' }), null],
    [{}, () => ({ code: 0, stdout: '', stderr: '' }), null],
  ];
  for (const [opts, opener, want] of cases) {
    const name = `${JSON.stringify(opts)} ${opener.toString().slice(6, 70)}`;
    const r = await preview({ ...opts, ui: recordingUi() }, { opener });
    assert.ok(!r.opened.startsWith('error:'), `${name}: 開くものを打たない: ${r.opened}`);
    if (!want) {
      assert.equal(r.pageError, null, `${name}: 開けたのにページの誤りを出した: ${r.pageError}`);
      assert.equal(r.linkError, null, `${name}: 開けたのにリンクの誤りを出した: ${r.linkError}`);
      assert.deepEqual(r.linkShown, [], `${name}: 開けたのに Markdown に誤りを描いた`);
      continue;
    }
    assert.match(r.pageError ?? '', want, `${name}: ページの Open in browser の誤りが ${r.pageError}`);
    assert.match(r.linkError ?? '', want, `${name}: Markdown のリンクの誤りが ${r.linkError}`);
    assert.ok(r.linkShown.some((t) => want.test(t)), `${name}: Markdown の画面にリンクの誤りを描かない: ${r.linkShown}`);
  }
});

await check('files-plus: 手元で base64 を戻す exec が例外で止まるか失敗しても、cache に .b64 も戻しかけの画像も残さない', async () => {
  const thrown = () => { throw new Error('exec was ended'); };
  const failed = (cmd, a, o) => {
    // Fails after writing part of the picture, as a decode cut short does.
    if (cmd === 'sh') spawnSync('sh', ['-c', 'printf P > "$1"', 'x', a.at(-1)], { cwd: o.cwd });
    return { code: 1, stdout: '', stderr: 'base64: invalid input\n' };
  };
  for (const opts of [{}, { on: 'box1' }, { platform: 'windows', wsl: 'Ubuntu' }, { platform: 'windows', on: 'box1' }]) {
    for (const decode of [thrown, failed]) {
      const name = `${JSON.stringify(opts)} ${decode === thrown ? '例外' : '失敗'}`;
      const { picture, left } = await preview(opts, { decode });
      assert.ok(!picture.got && picture.error, `${name}: 画像を誤りにしない`);
      assert.deepEqual(left, [], `${name}: cache に残った: ${left}`);
    }
  }
  // The case that must still copy: the decode works, and only the picture stays.
  const { picture, left } = await preview({ on: 'box1' });
  assert.equal(picture.error, null, `戻せたのに誤りになった: ${picture.error}`);
  assert.deepEqual(left, [picture.got.split('/').pop()], `cache に画像のほかが残った: ${left}`);
});

await check('files-plus: 大きさと時刻の Get-Item は -Force で読み、Windows の隠しファイルの画像も寸法を読んで写す（手元の Windows と別のマシンの Windows）', async () => {
  for (const opts of [{ platform: 'windows' }, { on: 'win1', noSh: true }]) {
    const { picture, diagram, own } = await preview(opts, { hidden: true });
    assert.equal(picture.error, null, `${JSON.stringify(opts)}: 隠しファイルの画像が誤りになった: ${picture.error}`);
    assert.ok(picture.got, `${JSON.stringify(opts)}: 隠しファイルの画像を写さない`);
    assert.equal(diagram.error, null, `${JSON.stringify(opts)}: 隠しファイルの図が誤りになった: ${diagram.error}`);
    const info = own.filter(([c, a]) => c === 'powershell' && a.at(-1).includes('LastWriteTimeUtc'));
    assert.ok(info.length && info.every(([, a]) => a.at(-1).includes('Get-Item -LiteralPath $p -Force ')), `${JSON.stringify(opts)}: 大きさと時刻を -Force で読まない`);
  }
});

await check('files-plus: 自分で読むものは普通のファイルだけで、FIFO は読まずに止まらず誤りにし、空のファイルは cache に残さない（本物の sh で）', async () => {
  const tmp = await mkdtemp(path.join(os.tmpdir(), 'files-plus-kinds-'));
  try {
    await mkdir(`${tmp}/docs`);
    const make = async (kind) => {
      for (const f of ['shot.png', 'flow.mmd', 'page.html']) await rm(`${tmp}/docs/${f}`, { force: true, recursive: true });
      for (const f of ['shot.png', 'flow.mmd']) {
        if (kind === 'fifo') assert.equal(spawnSync('mkfifo', [`${tmp}/docs/${f}`]).status, 0, 'mkfifo できない');
        if (kind === 'empty') await writeFile(`${tmp}/docs/${f}`, '');
        if (kind === 'folder') await mkdir(`${tmp}/docs/${f}`);
        // missing: nothing is made.
        if (kind === 'file') await writeFile(`${tmp}/docs/${f}`, f.endsWith('.png') ? 'PNG' : 'graph TD\n  A --> B');
      }
    };
    for (const opts of [{}, { on: 'box1' }, { platform: 'windows', wsl: 'Ubuntu' }]) {
      for (const [kind, want] of [['fifo', /^Not a regular file: not read$/], ['folder', /^Not a regular file: not read$/], ['empty', /^This file is empty$/], ['missing', /No such file/], ['file', null]]) {
        await make(kind);
        const name = `${JSON.stringify(opts)} ${kind}`;
        const { stopped, picture, bytes, left, diagram } = await preview({ ...opts, here: { active: true, cwd: tmp } }, { real: true });
        assert.equal(stopped, 0, `${name}: sh が返らず、時間切れで止めた（読んで止まった）`);
        if (!want) {
          assert.equal(picture.error, null, `${name}: 画像が誤りになった: ${picture.error}`);
          assert.equal(bytes, 'PNG', `${name}: 画像の bytes が cache に届かない`);
          assert.equal(diagram.error, null, `${name}: 図が誤りになった: ${diagram.error}`);
          continue;
        }
        assert.match(picture.error ?? '', want, `${name}: 画像の誤りが ${picture.error}`);
        assert.deepEqual(left, [], `${name}: cache に残った: ${left}`);
        if (kind !== 'empty') assert.match(diagram.error ?? '', want, `${name}: 図の誤りが ${diagram.error}`);
      }
    }
  } finally { await rm(tmp, { recursive: true, force: true }); }
});

await check('files-plus: 大きさを読んだあと写す前に、ファイルが FIFO に替わるか空になっても、読んで止まらず誤りにし、cache に残さない', async () => {
  const tmp = await mkdtemp(path.join(os.tmpdir(), 'files-plus-swap-'));
  try {
    await mkdir(`${tmp}/docs`);
    for (const opts of [{}, { on: 'box1' }, { platform: 'windows', wsl: 'Ubuntu' }]) {
      await rm(`${tmp}/docs/shot.png`, { force: true });
      await writeFile(`${tmp}/docs/shot.png`, 'PNG');
      const swap = (file) => { if (file.endsWith('shot.png')) { spawnSync('rm', ['-f', file]); spawnSync('mkfifo', [file]); } };
      const { stopped, picture, left } = await preview({ ...opts, here: { active: true, cwd: tmp } }, { real: true, afterStat: swap });
      assert.equal(stopped, 0, `${JSON.stringify(opts)}: sh が返らず、時間切れで止めた（FIFO を読んで止まった）`);
      assert.equal(picture.error, 'Not a regular file: not read', `${JSON.stringify(opts)}: 替わった FIFO の誤りが ${picture.error}`);
      assert.deepEqual(left, [], `${JSON.stringify(opts)}: cache に残った: ${left}`);
    }
  } finally { await rm(tmp, { recursive: true, force: true }); }
  // Emptied between: base64 prints nothing for a file whose size was read as 3.
  for (const opts of [{}, { on: 'win1', noSh: true }]) {
    const { picture, left } = await preview(opts, { b64: '' });
    assert.equal(picture.error, 'This file is empty', `${JSON.stringify(opts)}: 空になったファイルの誤りが ${picture.error}`);
    assert.deepEqual(left, [], `${JSON.stringify(opts)}: cache に残った: ${left}`);
  }
});

await check('files-plus: 図の大きさを読んだあとに本文が上限を超えて育ったら、切れた本文を描かずに大きすぎると出す', async () => {
  const tmp = await mkdtemp(path.join(os.tmpdir(), 'files-plus-flow-'));
  try {
    await mkdir(`${tmp}/docs`);
    await writeFile(`${tmp}/docs/flow.mmd`, 'graph TD\n  A --> B');
    const grow = (file) => { if (file.endsWith('flow.mmd')) spawnSync('sh', ['-c', 'head -c 1100000 /dev/zero | tr "\\0" " " >> "$1"', 'x', file]); };
    const { diagram } = await preview({ here: { active: true, cwd: tmp } }, { real: true, afterStat: grow });
    assert.match(diagram.error ?? '', /^Too large to draw/);
  } finally { await rm(tmp, { recursive: true, force: true }); }
});

await check('files-plus: 大きさを読んだあと写す前にファイルが育つと（exec が 8 MiB で切った base64 も）、base64 の長さが大きさと合わないので、写しを cache に残さず理由を出す', async () => {
  const want = 'The file changed while it was copied: not copied';
  // The fake base64: the bytes of a file that grew from 3 bytes, whole or cut short as exec cuts at 8 MiB.
  for (const b64 of [`${Buffer.from('PNGPNG').toString('base64')}\n`, `${Buffer.alloc(6 * 1024 * 1024).toString('base64').slice(0, 8 * 1024 * 1024)}`]) {
    for (const opts of [{}, { on: 'box1' }, { platform: 'windows', wsl: 'Ubuntu' }, { on: 'win1', noSh: true }]) {
      const name = `${JSON.stringify(opts)} ${b64.length} 字`;
      const { picture, left } = await preview(opts, { b64 });
      assert.equal(picture.error, want, `${name}: 育ったファイルの誤りが ${picture.error}`);
      assert.deepEqual(left, [], `${name}: cache に残った: ${left}`);
    }
  }
  // Real sh: the file grows after its size was read.
  const tmp = await mkdtemp(path.join(os.tmpdir(), 'files-plus-grow-'));
  try {
    await mkdir(`${tmp}/docs`);
    for (const opts of [{}, { on: 'box1' }, { platform: 'windows', wsl: 'Ubuntu' }]) {
      await writeFile(`${tmp}/docs/shot.png`, 'PNG');
      const grow = (file) => { if (file.endsWith('shot.png')) spawnSync('sh', ['-c', 'printf PNGPNG >> "$1"', 'x', file]); };
      const { picture, left } = await preview({ ...opts, here: { active: true, cwd: tmp } }, { real: true, afterStat: grow });
      assert.equal(picture.error, want, `${JSON.stringify(opts)}: 育ったファイルの誤りが ${picture.error}`);
      assert.deepEqual(left, [], `${JSON.stringify(opts)}: cache に残った: ${left}`);
      // Grown inside the last 3-byte block (4 bytes to 5): the base64 has the same length, and the copy is the
      // whole file as it is now, not cut (a later look reads a new size and time, so a new name).
      await writeFile(`${tmp}/docs/shot.png`, 'PNGP');
      const inBlock = await preview({ ...opts, here: { active: true, cwd: tmp } }, { real: true, afterStat: (file) => { if (file.endsWith('shot.png')) spawnSync('sh', ['-c', 'printf X >> "$1"', 'x', file]); } });
      assert.equal(inBlock.picture.error, null, `${JSON.stringify(opts)}: 塊の中で育ったファイルが誤りになった: ${inBlock.picture.error}`);
      assert.equal(inBlock.bytes, 'PNGPX', `${JSON.stringify(opts)}: 塊の中で育ったファイルの写しが切れた: ${inBlock.bytes}`);
    }
  } finally { await rm(tmp, { recursive: true, force: true }); }
});

await check('files-plus: a picture is read as one line of base64 where base64 has no -w and wraps at 76, and a failed read is an error that leaves nothing in the cache, even if all of it was printed', async () => {
  const tmp = await mkdtemp(path.join(os.tmpdir(), 'files-plus-wrap-'));
  const real = spawnSync('sh', ['-c', 'command -v base64'], { encoding: 'utf8' }).stdout.trim();
  // A base64 without -w, wrapping at 76 as GNU's does by default; `after` runs once it printed everything.
  const fake = async (after, filter = '') => {
    await writeFile(`${tmp}/bin/base64`, `#!/bin/sh\ncase "\${1:-}" in\n-d) exec ${real} "$@" ;;\n-*) echo "base64: invalid option $1" >&2; exit 64 ;;\nesac\n${real}${filter}\n${after}\n`);
    await chmod(`${tmp}/bin/base64`, 0o755);
  };
  try {
    await mkdir(`${tmp}/docs`); await mkdir(`${tmp}/bin`);
    // One line of base64, lines that end exactly at the wrap (57 bytes each), several lines, and the largest picture.
    for (const [opts, size] of [[{}, 3], [{}, 114], [{}, 200], [{ on: 'box1' }, 200], [{ platform: 'windows', wsl: 'Ubuntu' }, 200], [{}, 5 * 1024 * 1024]]) {
      const body = 'PNG-'.repeat(Math.ceil(size / 4)).slice(0, size), name = `${JSON.stringify(opts)} ${size} bytes`, outs = [];
      await writeFile(`${tmp}/docs/shot.png`, body);
      await fake(':');
      const { picture, bytes } = await preview({ ...opts, here: { active: true, cwd: tmp } },
        { real: true, bin: `${tmp}/bin`, printed: (script, r) => { if (script.includes('base64 <&3')) outs.push(r); } });
      assert.equal(picture.error, null, `${name}: the picture failed: ${picture.error}`);
      assert.ok(bytes === body, `${name}: the picture's bytes differ`);
      assert.equal(outs[0]?.status, 0, `${name}: not read, or the read failed`);
      assert.ok(outs[0].stdout === Buffer.from(body).toString('base64'), `${name}: line breaks are left in what was read, or it differs`);
      if (size !== 200) continue;
      await fake('echo "base64: read error" >&2; exit 1');
      const failed = await preview({ ...opts, here: { active: true, cwd: tmp } }, { real: true, bin: `${tmp}/bin` });
      assert.equal(failed.picture.error, 'base64: read error', `${name}: the failed read is not in the exit code: ${failed.picture.error}`);
      assert.deepEqual(failed.left, [], `${name}: left in the cache: ${failed.left}`);
    }
    // Lines ended with CR LF are joined too, and a failure of what joins them is not read as an empty file.
    const at = { here: { active: true, cwd: tmp } }, run = { real: true, bin: `${tmp}/bin` };
    await writeFile(`${tmp}/docs/shot.png`, 'PNG-'.repeat(50));
    await fake(':', " | sed 's/$/\\r/'");
    const crlf = await preview(at, run);
    assert.equal(crlf.picture.error, null, `CR LF: the picture failed: ${crlf.picture.error}`);
    await fake(':');
    await writeFile(`${tmp}/bin/tr`, '#!/bin/sh\necho "tr: broken" >&2\nexit 1\n'); await chmod(`${tmp}/bin/tr`, 0o755);
    const joined = await preview(at, run);
    assert.equal(joined.picture.error, 'tr: broken', `the failure of what joins the lines: ${joined.picture.error}`);
    assert.deepEqual(joined.left, [], `left in the cache: ${joined.left}`);
  } finally { await rm(tmp, { recursive: true, force: true }); }
});

await check('files-plus: a picture that grows to 300 MB, or is swapped for such a file, after its size was read is printed as it is read, not held in memory first', async () => {
  const tmp = await mkdtemp(path.join(os.tmpdir(), 'files-plus-huge-'));
  try {
    await mkdir(`${tmp}/docs`);
    for (const [name, script] of [['grown', 'truncate -s 300M "$1"'], ['swapped', 'truncate -s 300M "$1.new" && mv "$1.new" "$1"']]) {
      await writeFile(`${tmp}/docs/shot.png`, 'PNG');
      let took = null;
      const printed = (s, r) => { if (s.includes('base64 <&3')) took ??= r; };
      const afterStat = (file) => { if (file.endsWith('shot.png')) assert.equal(spawnSync('sh', ['-c', script, 'x', file]).status, 0); };
      const { picture, left } = await preview({ here: { active: true, cwd: tmp } }, { real: true, afterStat, printed });
      assert.ok(picture.error && !picture.got, `${name}: not an error`);
      assert.deepEqual(left, [], `${name}: left in the cache: ${left}`);
      // It printed while it read: what was asked for was cut, not waited for until the time limit.
      assert.ok(took.stdout.length > 0, `${name}: nothing was printed while it was read (all of it is held in memory)`);
    }
  } finally { await rm(tmp, { recursive: true, force: true }); }
});

await check('files-plus: 開くのを待つ間に別のファイルへ移るか、同じファイルに戻るか、別のリンクを押したら、遅れて返った前のリンクの誤りを出さない', async () => {
  const waits = [];
  const answer = (cmd) => (cmd === 'xdg-open' ? new Promise((r) => waits.push(r)) : undefined);
  const pane = await filesPane({ answer });
  const v = await pane.open();
  const tick = () => new Promise((r) => setTimeout(r, 20));
  const notes = () => { v.show(null); v.file = 'docs/notes.md'; v.markdown = { path: 'docs/notes.md', text: '', room: 300, blocks: [] }; };
  const failing = { code: 3, stdout: '', stderr: 'no browser\n' };
  // Away and back to the same file before the first link's failure comes back.
  notes();
  v.followLink('https://example.com/a', pane.cx); await tick();
  notes(); await tick();
  waits.shift()(failing); await tick();
  assert.equal(v.browserError, null, `戻ったファイルに前のリンクの誤りを出した: ${v.browserError}`);
  // A second link opened while the first still waits: the first's late failure is not the second's.
  v.followLink('https://example.com/a', pane.cx); await tick();
  v.followLink('https://example.com/b', pane.cx); await tick();
  waits.pop()({ code: 0, stdout: '', stderr: '' }); await tick();
  waits.shift()(failing); await tick();
  assert.equal(v.browserError, null, `後のリンクが開けたのに前のリンクの誤りを出した: ${v.browserError}`);
  // The case that must still show: the link's own failure.
  v.followLink('https://example.com/c', pane.cx); await tick();
  waits.shift()(failing); await tick();
  assert.equal(v.browserError, 'no browser', 'リンクの誤りを出さない');
});

// Two copies of one picture started in the same millisecond (one Markdown file naming it twice), the
// first decode or copy succeeding and the second failing: the failure removes only what it made.
// `random` fixes Math.random, so a random tag in the name can't keep the two copies apart.
async function twin(opts, how, random = null) {
  const home = await mkdtemp(path.join(os.tmpdir(), 'files-plus-twin-'));
  const fsMod = { mkdir, readdir, writeFile, unlink, exists: (p) => access(p).then(() => true, () => false) };
  let tries = 0, arrived, wrote;
  const second = new Promise((r) => { arrived = r; }), written = new Promise((r) => { wrote = r; });
  const quoted = (s) => [...s.matchAll(/'((?:[^']|'')*)'/g)].map((m) => m[1].replace(/''/g, "'"));
  const answer = (cmd, a, o) => {
    const ok = (stdout) => ({ code: 0, stdout, stderr: '' });
    const script = cmd === 'sh' ? a[1] : cmd === 'powershell' ? a.at(-1) : '';
    const copy = a[1] === 'base64 -d "$1" > "$2"' || /CopyTo\(\$o\)|WriteAllBytes/.test(script);
    if (copy) {
      const first = ++tries === 1;
      // Where the copy goes: sh gets names in the cache folder, PowerShell the full paths.
      const out = cmd === 'sh' ? path.join(o.cwd, a.at(-1)) : quoted(script).filter((q) => q.includes('/cache/files-plus/')).at(-1);
      // The first waits for the second to start (both missed the cache), writes, and only then the second fails.
      if (first) {
        return Promise.race([second, new Promise((r) => setTimeout(r, 1000))]).then(() => {
          spawnSync('sh', ['-c', 'printf PNG > "$1"', 'x', out]); wrote(); return ok('');
        });
      }
      arrived();
      return written.then(() => {
        spawnSync('sh', ['-c', 'printf P > "$1"', 'x', out]);
        if (how === 'throw') throw new Error('exec was ended');
        return { code: 1, stdout: '', stderr: 'cannot copy\n' };
      });
    }
    if (/%s %Y|LastWriteTimeUtc/.test(script)) return ok('3 1700000000\n');
    if (/base64 <&3|ToBase64String/.test(script)) return ok(`${Buffer.from('PNG').toString('base64')}\n`);
    return undefined;
  };
  // A clock that stands still: both copies start in the same millisecond.
  const pane = await filesPane({ ...opts, home, fsMod, answer, globals: { Date: class extends Date { static now() { return 1797000000000; } },
    ...(random === null ? {} : { Math: Object.assign(Object.create(Math), { random: () => random }) }) } });
  try {
    const v = await pane.open();
    v.file = 'docs/notes.md';
    v.renderMarkdown('docs/notes.md', '![a](shot.png)\n\n![b](shot.png)\n', v.context, pane.cx);
    const blocks = () => v.markdown.blocks.filter((b) => b.kind === 'image');
    for (let i = 0; i < 300 && !blocks().every((b) => b.picture || b.error); i++) await new Promise((r) => setTimeout(r, 10));
    const done = blocks().filter((b) => b.picture);
    const kept = await Promise.all(done.map((b) => readFile(`${home}/${b.picture}`, 'utf8').catch(() => null)));
    const left = (await readdir(`${home}/cache/files-plus`).catch(() => [])).sort();
    return { tries, done: done.length, failed: blocks().filter((b) => b.error).length, kept, left };
  } finally { await rm(home, { recursive: true, force: true }); }
}

for (const [label, opts, how] of [
  ['手元の sh の戻しが例外で止まる', {}, 'throw'],
  ['別のマシンの画像の sh の戻しが書きかけて失敗する', { on: 'box1' }, 'fail'],
  ['WSL の sh の戻しが書きかけて失敗する', { platform: 'windows', wsl: 'Ubuntu' }, 'fail'],
  ['Windows の PowerShell の戻しが書きかけて失敗する', { platform: 'windows', on: 'box1' }, 'fail'],
  ['Windows の Copy-Item が書きかけて失敗する', { platform: 'windows' }, 'fail'],
]) {
  for (const random of [null, 0.5]) await check(`files-plus: 同じ画像を同じミリ秒に2つ写し、片方が失敗しても、成功した写しは消えずに残る（${label}${random === null ? '' : '・乱数が同じ値'}）`, async () => {
    const r = await twin(opts, how, random);
    assert.equal(r.tries, 2, `写しを2回打たない: ${r.tries}`);
    assert.equal(r.done, 1, `成功した写しが1つでない: ${r.done}`);
    assert.equal(r.failed, 1, `失敗した写しが1つでない: ${r.failed}`);
    assert.deepEqual(r.kept, ['PNG'], `成功した写しが消えたか壊れた: ${JSON.stringify(r.kept)}`);
    assert.equal(r.left.length, 1, `cache に成功した写しのほかが残った: ${r.left}`);
  });
}

await check('files-plus: 同じ repo の git status は、パネルが2つでも1回で、急がない読み直しとウィンドウが裏にある間は打たない（App 0.1.18 の直し）', async () => {
  const here = { active: true };
  const { statuses, start, settle, timers, cx } = await filesPane({ here });
  // Two panels on the same folder (the Files panel and a bare Files in a layout) start together.
  const a = start(), b = start();
  await settle(a, b);
  assert.equal(statuses().length, 1, `git status を ${statuses().length} 回打った`);
  assert.ok(statuses()[0][1].includes('--untracked-files=all'), `git status の引数: ${statuses()[0][1]}`);
  assert.equal(fromMod(a.marks)['/r/a.txt'], 'M', '印が付かない');
  assert.equal(fromMod(b.marks)['/r/a.txt'], 'M', '2つ目のパネルに印が付かない');
  assert.deepEqual(timers, [500, 500], '見回りの間隔が 0.1.21 の形でない');
  a.refreshIfDue(cx);
  assert.equal(a.loading, false, 'まだ要らない読み直しを始めた');
  // A refresh asked for while the window is in the back lists the folder but runs no git.
  here.active = false;
  a.refresh(cx);
  await settle(a);
  assert.equal(statuses().length, 1, 'ウィンドウが裏にある間に git status を打った');
  // And the same refresh with the window in front does scan again (the check above can fail).
  here.active = true;
  a.refresh(cx);
  await settle(a);
  assert.equal(statuses().length, 2, 'ウィンドウが前にあっても git status を打たない');
});

await check('files-plus: ウィンドウが裏の間は、Herdr の Files と同じく、パネルを開いたときとフォルダを替えたときの 1 回だけ git status を打ち、その後の読み直しと見回りでは打たない', async () => {
  const here = { active: false };
  const { statuses, open, settle, cx } = await filesPane({ here });
  const a = await open();
  assert.equal(statuses().length, 1, `開いたときに git status を ${statuses().length} 回打った（Herdr の Files は 1 回）`);
  // The look-around after the panel is due, and a refresh asked for: no git while in the back.
  a.context.pollAt = 0;
  a.refreshIfDue(cx);
  await settle(a);
  a.refresh(cx);
  await settle(a);
  assert.equal(statuses().length, 1, '裏にある間の見回りか読み直しで git status を打った');
  // The window goes to the back during the 25 ms before the scan: that scan is not run.
  here.active = true;
  a.refresh(cx);
  here.active = false;
  await settle(a);
  assert.equal(statuses().length, 1, '走査の前に裏になったのに git status を打った');
  // Moving to another folder in the back: one scan for the new folder, then none.
  here.cwd = '/s';
  a.refresh(cx);
  await settle(a);
  assert.equal(statuses().length, 2, '裏でフォルダを替えたときに 1 回打たない');
  assert.equal(a.root, '/s', '替えたフォルダを読んでいない');
  assert.equal(fromMod(a.marks)['/s/a.txt'], 'M', '替えたフォルダに印が付かない');
  a.refresh(cx);
  await settle(a);
  assert.equal(statuses().length, 2, 'フォルダを替えたあと、裏の読み直しで git status を打った');
});

await check('files-plus: props の bare で、枠と角の丸みを外し、見出しを低くする（App 0.1.19 の埋め込み）。プレビューのボタンは残る', async () => {
  const draw = async (bare) => {
    const p = await filesPane({ ui: recordingUi(), bare });
    const v = await p.open();
    v.file = 'docs/a.md'; v.markdown = { path: 'docs/a.md', text: '', room: 300, blocks: [] }; v.html = null;
    return v.render(p.cx);
  };
  const framed = await draw(false), bare = await draw(true);
  assert.deepEqual(args(framed, 'rounded'), [[10]], 'ふだんの形に角の丸みが無い');
  assert.deepEqual(args(bare, 'rounded'), [], 'bare で角を丸めた');
  assert.deepEqual(args(bare, 'border_1'), [], 'bare で枠を描いた');
  assert.deepEqual(args(bare.kids[0], 'h'), [[32]]);
  assert.deepEqual(args(framed.kids[0], 'h'), [[42]]);
  for (const root of [framed, bare]) assert.ok(byId(root, 'files-md-mode'), 'Markdown の Source / Preview のボタンが無い');
});

// The waiting mod against a fake exec: what `andon waiting list --json` printed, drawn (ADR-0042 acceptance 10).
const textOf = (root) => walk(root).flatMap((n) => args(n, 'child').map((a) => a[0])).filter((c) => typeof c === 'string');
const SAMPLE_WAITING = {
  version: 1, at: '2026-11-21T10:00:00Z', project: 'sample-site',
  slots: { limit: 4, working: 3, waiting: 2, free: 1 },
  items: [
    { kind: 'merge', id: 'S-0021', title: '名指しの口を足す', since: '2026-11-21T04:43:35Z', question: 'S-0021#1',
      pr: 'https://github.com/example/sample-site/pull/41', reason: 'delegation: merge=B < tier C', holds: ['S-0022', 'S-0023'] },
    { kind: 'decision', id: 'S-0030', title: '書き出しの形を決める', since: '2026-11-21T02:12:13Z', question: 'S-0030#1',
      ask: { kind: 'users', question: '書き出しは CSV だけにするか', facts: ['依頼書の「やること」'], reason: '利用者に見える',
        options: [{ label: 'CSV だけ', pick: true }, { label: 'Excel も' }] }, answerable: true, holds: [] },
    { kind: 'task', id: 'S-0031', title: 'image を焼き直す', since: '2026-11-21T08:55:43Z', holds: [] },
  ],
};
// `answer` is what `andon waiting answer` gives (a reply, or an Error it throws); by default it wrote.
// `tree` is what layout() gives (null: no layout read), `commands` what nextCommand() hands over in turn.
// here.focused is whether the pane holds the keyboard.
async function waitingPane(reply, { cwd = '/srv/cell/projects/sample-site', terms = [], answer = { code: 0, stdout: 'answered\n', stderr: '' }, tree = null, commands = [], handoff = { code: 0, stdout: 'handoff text\n', stderr: '' }, opener = null, platform = 'linux' } = {}) {
  const calls = { exec: [], run: [], focus: 0, clip: [] };
  // The focused folder; a test moves it by setting here.cwd.
  // here.visible is what window().visible gives (undefined: an App without it).
  const here = { cwd, focused: false, tree, visible: undefined };
  const ns = await load(`${HOST}/waiting`, {
    layout: () => here.tree, nextCommand: () => (commands.length ? Promise.resolve(commands.shift()) : new Promise(() => {})),
    spaces: () => [{ id: 's1', active: true, machine: null, folder: here.cwd }], panes: () => [{ pane: 'p1', cwd: here.cwd }],
    focused: () => ({ pane: 'p1' }), terminals: () => terms, theme: () => THEME, window: () => ({ platform, visible: here.visible }),
    run: (cmd, a) => calls.run.push([cmd, fromMod(a)]),
    exec: async (cmd, a, opts = {}) => {
      calls.exec.push([cmd, fromMod(a), { cwd: opts.cwd, on: opts.on ?? null }]);
      if (opener && ['explorer.exe', 'xdg-open', 'open'].includes(cmd)) return opener(cmd, fromMod(a));
      if (cmd !== 'andon') return { code: 0, stdout: '', stderr: '' };
      if (a[1] === 'answer') { if (answer instanceof Error) throw answer; return answer; }
      if (a[0] === 'task') { if (handoff instanceof Error) throw handoff; return handoff; }
      if (reply instanceof Error) throw reply;
      return typeof reply === 'function' ? reply() : reply;
    },
  }, recordingUi());
  const v = new ns.default();
  let pending = [];
  const timers = [];
  const cx = { spawn: (fn) => pending.push(fn(cx)), settle: () => Promise.all(pending), notify: () => {}, timer: { every: (ms, fn) => timers.push([ms, fn]), after() {} }, stop_propagation() {},
    write_to_clipboard: (s) => calls.clip.push(s),
    focus_handle: () => ({ focus() { calls.focus++; here.focused = true; }, is_focused: () => here.focused }) };
  v.init({}, cx);
  // The nextCommand loop, spawned last in init, never ends (no command comes): wait only for the read.
  pending.pop();
  await Promise.all(pending);
  // One turn of the clock: every timer fires once, then what it spawned runs to its end.
  const tick = async () => { for (const [, fn] of timers) fn(cx); await Promise.all(pending); };
  return { v, calls, cx, ns, here, timers, tick, draw: () => v.render(cx) };
}
const json = (o) => ({ code: 0, stdout: JSON.stringify(o), stderr: '' });

// オーナー待ちの一覧を mod に出す（ADR-0042 決めたこと 2）
await check('waiting: andon waiting list --json をフォーカスした pane のフォルダで呼び、枠の行とオーナー待ちの行を出力の並びのまま描く（ADR-0042 受け入れ条件 10）', async () => {
  const { calls, draw } = await waitingPane(json(SAMPLE_WAITING));
  assert.deepEqual(calls.exec, [['andon', ['waiting', 'list', '--json'], { cwd: '/srv/cell/projects/sample-site', on: null }]]);
  const tree = draw();
  assert.deepEqual(textOf(byId(tree, 'waiting-slots')), ['Slots 3/4 working · 2 waiting on you']);
  const rows = walk(tree).map((n) => last(n, 'id')).filter((id) => /^waiting-row-/.test(id ?? ''));
  assert.deepEqual(rows, ['waiting-row-S-0021', 'waiting-row-S-0030-1', 'waiting-row-S-0031'], '出力の並びのままでない');
  assert.deepEqual(['S-0021', 'S-0030-1', 'S-0031'].map((id) => textOf(byId(tree, `waiting-kind-${id}`))[0]), ['Merge', 'Decide', 'Do']);
  const all = textOf(tree);
  assert.ok(all.includes('S-0021 名指しの口を足す') && all.includes('· 2 waiting behind'), `行の中身: ${all}`);
  assert.ok(!all.includes('Needs you'), '見出しを Needs you にした');
  // Nothing waiting: the slots line and one line.
  const empty = (await waitingPane(json({ ...SAMPLE_WAITING, items: [], slots: { ...SAMPLE_WAITING.slots, waiting: 0 } }))).draw();
  assert.ok(byId(empty, 'waiting-slots') && textOf(byId(empty, 'waiting-empty'))[0] === 'Nothing is waiting on you', '待ちが無いときの形');
  // An older andon's waiting_full, even true, adds no "full" and keeps the color (ADR-0065 acceptance 7; ADR-0065 決めたこと 6).
  const slotColor = (root) => args(byId(root, 'waiting-slots'), 'text_color').map((a) => a[0]);
  assert.deepEqual(slotColor(tree), [THEME.muted]);
  const full = (await waitingPane(json({ ...SAMPLE_WAITING, slots: { limit: 2, working: 2, waiting: 2, free: 0, waiting_full: true } }))).draw();
  assert.deepEqual(textOf(byId(full, 'waiting-slots')), ['Slots 2/2 working · 2 waiting on you']);
  assert.deepEqual(slotColor(full), [THEME.muted], '待ちが上限以上で色を変えた');
  // Nowhere in the pane, not only the slots line's own node: no "full", no blocked color.
  const painted = (root) => [...colors(root), ...walk(root).flatMap((n) => args(n, 'border_color').map((a) => a[0]))];
  assert.ok(!textOf(full).some((s) => /full/i.test(s)), `「full」を描いた: ${textOf(full)}`);
  assert.ok(!painted(full).includes(THEME.blocked), '待ちが上限以上で blocked の色を使った');
  assert.ok(!painted(tree).includes(THEME.blocked), 'ふだんの描き方で blocked の色を使った（上の行が何も見ない）');
});

await check('waiting: 行を開くと問いの文・事実・選択肢・後ろで待つ課題が出て、マージの依頼は PR を開け、Chief of Staff へ行ける。選ぶ前は答えるボタンが無い（ADR-0042 受け入れ条件 10）', async () => {
  const cos = { address: 't1', state: 'live', labels: { project: 'sample-site', role: 'chief-of-staff' } };
  const { v, calls, draw, cx } = await waitingPane(json(SAMPLE_WAITING), { terms: [cos, { address: 't2', state: 'live', labels: { project: 'other', role: 'chief-of-staff' } }] });
  let tree = draw();
  assert.ok(!byId(tree, 'waiting-detail-S-0030-1'), '開く前から中身が出た');
  const click = (node) => { const [fn] = args(node, 'on_click').at(-1); fn({}, cx); };
  click(byId(tree, 'waiting-head-S-0030-1'));
  tree = draw();
  const detail = byId(tree, 'waiting-detail-S-0030-1');
  assert.ok(detail, '開いた行の中身が無い');
  const said = textOf(detail);
  for (const want of ['書き出しは CSV だけにするか', '· 依頼書の「やること」', '利用者に見える', '1. CSV だけ (recommended)', '2. Excel も']) assert.ok(said.includes(want), `${want} が無い: ${said}`);
  assert.ok(!byId(tree, 'waiting-answer-S-0030-1'), '選ぶ前から答えるボタンがある');
  click(byId(tree, 'waiting-cos-S-0030-1'));
  assert.deepEqual(calls.run.at(-1), ['agent.focus', { terminal: 't1' }], '別のプロジェクトの Chief of Staff へ行った');
  click(byId(tree, 'waiting-head-S-0021'));
  tree = draw();
  assert.ok(textOf(byId(tree, 'waiting-detail-S-0021')).includes('S-0022, S-0023'), '後ろで待つ課題が出ない');
  click(byId(tree, 'waiting-pr-S-0021'));
  assert.deepEqual(calls.exec.at(-1), ['xdg-open', ['https://github.com/example/sample-site/pull/41'], { cwd: undefined, on: null }]);
  assert.ok(!byId(tree, 'waiting-pr-S-0030-1') && !byId(tree, 'waiting-pr-S-0031'), 'マージの依頼でない行に PR のボタンがある');
  v.toggle('S-0030-1');
  assert.ok(!byId(draw(), 'waiting-detail-S-0030-1'), 'もう一度押しても閉じない');
});

await check('waiting: 出力が読めない・version が 1 でない・command が無い・失敗したときは理由を 1 行で出し、ほかを描かない（ADR-0042 受け入れ条件 10）', async () => {
  const cases = [
    [{ code: 0, stdout: 'not json', stderr: '' }, /not JSON/],
    [json({ ...SAMPLE_WAITING, version: 2 }), /version 2; this pane reads version 1/],
    [{ code: 127, stdout: '', stderr: 'sh: andon: not found' }, /^This cell has no andon: update/],
    // The cell's andon refuses the name (exit 2): older (no such command) or newer (renamed) than the pane (ADR-0053 decision 9).
    [{ code: 2, stdout: '', stderr: 'andon: 知らない sub-command: waiting\nusage: andon <sub-command>' }, /^This cell's andon and this pane are different versions: reinstall the host parts$/],
    [{ code: 2, stdout: '', stderr: 'andon: 知らないコマンド: waiting list。近いのは andon waiting\nandon help で一覧を出す。' }, /^This cell's andon and this pane are different versions: reinstall the host parts$/],
    [{ code: 2, stdout: '', stderr: 'andon: andon waiting は andon waiting list に名前が変わった（古い名前では動かない）。andon waiting list で打ち直す' }, /^This cell's andon and this pane are different versions: reinstall the host parts$/],
    // Another exit 2 is a failure like any other, with its first line.
    [{ code: 2, stdout: '', stderr: 'andon waiting list: プロジェクトが決まらない\nmore' }, /^andon waiting list failed: andon waiting list: プロジェクトが決まらない$/],
    [new Error('spawn andon ENOENT'), /^Can't run andon waiting list: spawn andon ENOENT$/],
    [{ code: 1, stdout: '', stderr: 'andon waiting list: kanban が見つからない（projects/<slug>/ か担当の worktree で打つ）\nmore' }, /^andon waiting list failed: andon waiting list: kanban が見つからない/],
    [json({ version: 1, project: 'sample-site' }), /no slots or items/],
  ];
  for (const [reply, want] of cases) {
    const tree = (await waitingPane(reply)).draw();
    const said = textOf(byId(tree, 'waiting-reason') ?? { kids: [], calls: [] });
    assert.equal(said.length, 1, `理由が 1 行でない: ${said}`);
    assert.match(said[0], want);
    assert.ok(!said[0].includes('\n'), '理由が 2 行ある');
    assert.ok(!byId(tree, 'waiting-slots') && !byId(tree, 'waiting-list'), '理由と一緒に枠か行を描いた');
  }
});

// Answering a decision from the pane (ADR-0042 acceptance 18): only the answer button runs the command.
const clickOn = (cx) => (node) => { const [fn] = args(node, 'on_click').at(-1); fn({}, cx); };

await check('waiting: 判断の行で選択肢を選んだだけでは呼ばず、確かめのボタンを押したときだけ andon waiting answer を決まった引数で 1 回呼び、行が Answered に変わる（ADR-0042 受け入れ条件 18）', async () => {
  const { v, calls, draw, cx } = await waitingPane(json(SAMPLE_WAITING));
  const realExec = calls.exec;
  const click = clickOn(cx);
  click(byId(draw(), 'waiting-head-S-0030-1'));
  let tree = draw();
  assert.ok(!byId(tree, 'waiting-answer-S-0030-1'), '選ぶ前から答えるボタンがある');
  const before = realExec.length;
  click(byId(tree, 'waiting-option-S-0030-1-1'));
  await cx.settle();
  assert.equal(realExec.length, before, '選んだだけで command を呼んだ');
  tree = draw();
  const button = byId(tree, 'waiting-answer-S-0030-1');
  assert.ok(button, '選んだあとに答えるボタンが無い');
  assert.deepEqual(textOf(button), ['Answer "Excel も"']);
  click(button);
  await cx.settle();
  const answers = realExec.filter((c) => c[1][0] === 'waiting' && c[1][1] === 'answer');
  assert.equal(answers.length, 1, `andon waiting answer を ${answers.length} 回呼んだ`);
  assert.deepEqual(answers[0], ['andon', ['waiting', 'answer', 'S-0030#1', '--option', '2'], { cwd: '/srv/cell/projects/sample-site', on: null }]);
  tree = draw();
  assert.deepEqual(textOf(byId(tree, 'waiting-answered-S-0030-1')), ['· Answered: Excel も'], '行が Answered に変わらない');
  assert.deepEqual(textOf(byId(tree, 'waiting-answered-note-S-0030-1')), ['Answered: Excel も']);
  assert.ok(!byId(tree, 'waiting-answer-S-0030-1'), '答えたあとも答えるボタンがある');
  // Answered rows take no more picks: clicking an option again runs nothing.
  assert.equal(args(byId(tree, 'waiting-option-S-0030-1-0'), 'on_click').length, 0, '答えたあとも選択肢が押せる');
  // The next read without the question drops the row; with it, the row stays answered.
  v.refresh(cx);
  await cx.settle();
  assert.ok(byId(draw(), 'waiting-answered-S-0030-1'), '同じ問いがまだ一覧にあるのに Answered が消えた');
});

await check('waiting: answerable が true でない判断の行（戻せない決断・選択肢が無い・古い andon で欄が無い）とマージと手作業の行には、選択肢を押す口も答えるボタンも出さない（ADR-0042 受け入れ条件 18）', async () => {
  const irreversible = { ...SAMPLE_WAITING.items[1], id: 'S-0040', question: 'S-0040#2', answerable: false,
    ask: { ...SAMPLE_WAITING.items[1].ask, kind: 'irreversible' } };
  const noField = { ...SAMPLE_WAITING.items[1], id: 'S-0041', question: 'S-0041#1' };
  delete noField.answerable;
  const noAsk = { kind: 'decision', id: 'S-0042', title: '問いの JSON が無い', since: '2026-11-21T02:12:13Z', question: 'S-0042#1', answerable: false, holds: [] };
  const sample = { ...SAMPLE_WAITING, items: [...SAMPLE_WAITING.items, irreversible, noField, noAsk] };
  const { v, calls, draw, cx } = await waitingPane(json(sample));
  for (const id of ['S-0021', 'S-0031', 'S-0040-2', 'S-0041-1', 'S-0042-1']) v.toggle(id);
  const tree = draw();
  for (const id of ['S-0021', 'S-0031', 'S-0040-2', 'S-0041-1', 'S-0042-1']) {
    const detail = byId(tree, `waiting-detail-${id}`);
    assert.ok(detail, `${id} が開かない`);
    const pressable = walk(detail).filter((n) => /^waiting-option-/.test(String(last(n, 'id') ?? '')) && args(n, 'on_click').length > 0);
    assert.equal(pressable.length, 0, `${id} の選択肢が押せる`);
    assert.ok(!byId(tree, `waiting-answer-${id}`), `${id} に答えるボタンがある`);
  }
  for (const id of ['S-0040-2', 'S-0041-1', 'S-0042-1']) assert.ok(textOf(byId(tree, `waiting-detail-${id}`)).includes('Answer it to the Chief of Staff.'), `${id} に Chief of Staff へ答える案内が無い`);
  // The same check finds a pressable option where there is one.
  v.toggle('S-0030-1');
  const can = walk(byId(draw(), 'waiting-detail-S-0030-1')).filter((n) => /^waiting-option-/.test(String(last(n, 'id') ?? '')) && args(n, 'on_click').length > 0);
  assert.equal(can.length, 2, '押せる選択肢を拾う式が何も見ていない');
  assert.ok(!calls.exec.some((c) => c[1][1] === 'answer'), '押していないのに andon waiting answer を呼んだ');
});

await check('waiting: 予約済みのマージの行（reserved）は Reserved の印を出し、開くと予約の時刻と待っているものを出す。印の無い行・マージでない行には出さない（ADR-0068 決めたこと 13）', async () => {
  const merge = SAMPLE_WAITING.items[0];
  const order = { ...merge, reserved: { at: '2026-11-21T05:00:00Z', waiting: 'order' } };
  const none = { ...merge, id: 'S-0024', question: 'S-0024#1', reserved: { at: '2026-11-21T05:01:00Z' } };
  const plain = { ...merge, id: 'S-0025', question: 'S-0025#1' };
  const odd = { ...SAMPLE_WAITING.items[2], reserved: { at: '2026-11-21T05:02:00Z', waiting: 'order' } }; // マージでない行
  const sample = { ...SAMPLE_WAITING, items: [order, none, plain, SAMPLE_WAITING.items[1], odd] };
  const { v, draw } = await waitingPane(json(sample));
  for (const id of ['S-0021', 'S-0024', 'S-0025', 'S-0031']) v.toggle(id);
  const tree = draw();
  assert.deepEqual(textOf(byId(tree, 'waiting-reserved-mark-S-0021')), ['· Reserved'], '予約済みの印が無い');
  assert.deepEqual(textOf(byId(tree, 'waiting-reserved-S-0021')), ['Since 2026-11-21T05:00:00Z: waiting for an earlier PR']);
  assert.deepEqual(textOf(byId(tree, 'waiting-reserved-S-0024')), ['Since 2026-11-21T05:01:00Z: waiting for the dispatcher to update or merge it']);
  for (const id of ['S-0025', 'S-0031']) {
    assert.ok(!byId(tree, `waiting-reserved-mark-${id}`) && !byId(tree, `waiting-reserved-${id}`), `${id} に予約済みが出た`);
    assert.ok(byId(tree, `waiting-detail-${id}`), `${id} が開かない（予約済みが無いことを見る式が何も見ていない）`);
  }
  // 予約済みの行もマージの依頼のまま: PR を開ける
  assert.ok(byId(tree, 'waiting-pr-S-0021'), '予約済みの行に PR のボタンが無い');
});

await check('waiting: andon waiting answer が断ったときは理由を 1 行で出し、Answered にせず、選んだ選択肢を残す（ADR-0042 受け入れ条件 18）', async () => {
  const cases = [
    [{ code: 1, stdout: '', stderr: 'andon waiting answer: S-0030#1: 問いが開いていない（answered）。答え済みの問いには書かない\nmore' }, /^Not answered: andon waiting answer: S-0030#1: 問いが開いていない/],
    [{ code: 2, stdout: '', stderr: 'andon: 知らない sub-command' }, /^This cell's andon and this pane are different versions: reinstall the host parts$/],
    [{ code: 127, stdout: '', stderr: 'sh: andon: not found' }, /^This cell has no andon: update/],
    [new Error('spawn andon ENOENT'), /^Can't run andon waiting answer: spawn andon ENOENT$/],
  ];
  for (const [answer, want] of cases) {
    const { calls, draw, cx } = await waitingPane(json(SAMPLE_WAITING), { answer });
    const click = clickOn(cx);
    click(byId(draw(), 'waiting-head-S-0030-1'));
    click(byId(draw(), 'waiting-option-S-0030-1-0'));
    const read = calls.exec.length;
    click(byId(draw(), 'waiting-answer-S-0030-1'));
    await cx.settle();
    assert.equal(calls.exec.length, read + 1, 'andon waiting answer を 1 回呼んでいない');
    const tree = draw();
    const said = textOf(byId(tree, 'waiting-answer-failed-S-0030-1') ?? { kids: [], calls: [] });
    assert.equal(said.length, 1, `理由が 1 行でない: ${said}`);
    assert.match(said[0], want);
    assert.ok(!said[0].includes('\n'), '理由が 2 行ある');
    assert.ok(!byId(tree, 'waiting-answered-S-0030-1'), '断られたのに Answered にした');
    assert.deepEqual(textOf(byId(tree, 'waiting-answer-S-0030-1')), ['Answer "CSV だけ"'], '選んだ選択肢が消えた');
  }
});

// An owner issue with neither a question nor the mark only_owner (ADR-0057 decision 4): a decision row with no question number
// (ADR-0057 決めたこと 6).
const UNASKED = { kind: 'decision', id: 'S-0032', title: '公開の範囲を決める', since: '2026-11-21T09:10:00Z',
  reason: 'オーナーに聞く問いが置かれていない。判断なら問いを置き、オーナーにしかできない手作業なら印 only_owner を書く（Chief of Staff が直す）',
  answerable: false, holds: [] };

await check('waiting: 問いの番号の無い判断の行は課題の id で描き、開くと理由と Chief of Staff へ行く口を出し、選択肢も答えるボタンも出さない（ADR-0057 受け入れ条件 6）', async () => {
  const cos = { address: 't1', state: 'live', labels: { project: 'sample-site', role: 'chief-of-staff' } };
  const { v, calls, draw, cx } = await waitingPane(json({ ...SAMPLE_WAITING, items: [...SAMPLE_WAITING.items, UNASKED] }), { terms: [cos] });
  let tree = draw();
  const rows = walk(tree).map((n) => last(n, 'id')).filter((id) => /^waiting-row-/.test(id ?? ''));
  assert.deepEqual(rows, ['waiting-row-S-0021', 'waiting-row-S-0030-1', 'waiting-row-S-0031', 'waiting-row-S-0032'], '問いの番号の無い判断の行を課題の id で描かない');
  assert.equal(textOf(byId(tree, 'waiting-kind-S-0032'))[0], 'Decide');
  v.toggle('S-0032');
  tree = draw();
  const detail = byId(tree, 'waiting-detail-S-0032');
  assert.ok(detail, '開いた行の中身が無い');
  const said = textOf(detail);
  assert.ok(said.includes(UNASKED.reason), `理由が無い: ${said}`);
  assert.ok(said.includes('Answer it to the Chief of Staff.'), `Chief of Staff へ答える案内が無い: ${said}`);
  assert.ok(!said.some((x) => /^Question /.test(x)), `問いの番号の行を出した: ${said}`);
  const pressable = walk(detail).filter((n) => /^waiting-option-/.test(String(last(n, 'id') ?? '')) && args(n, 'on_click').length > 0);
  assert.equal(pressable.length, 0, '選択肢が押せる');
  assert.ok(!byId(tree, 'waiting-answer-S-0032'), '答えるボタンがある');
  clickOn(cx)(byId(tree, 'waiting-cos-S-0032'));
  assert.deepEqual(calls.run.at(-1), ['agent.focus', { terminal: 't1' }], 'Chief of Staff へ行けない');
  assert.ok(!calls.exec.some((c) => c[1][1] === 'answer'), 'andon waiting answer を呼んだ');
});

await check('waiting: 選んだあとにフォーカスが別のフォルダへ移ったら、前のフォルダで描いた行のボタンを押しても andon waiting answer を呼ばない（ADR-0042 受け入れ条件 18）', async () => {
  const { v, calls, draw, cx, here } = await waitingPane(json(SAMPLE_WAITING));
  const click = clickOn(cx);
  click(byId(draw(), 'waiting-head-S-0030-1'));
  click(byId(draw(), 'waiting-option-S-0030-1-0'));
  const stale = byId(draw(), 'waiting-answer-S-0030-1');
  assert.ok(stale, '選んだあとに答えるボタンが無い');
  // The timer reads the new place before the screen is drawn again: the old tree is still on screen.
  here.cwd = '/srv/cell/projects/other-site';
  v.refresh(cx);
  click(stale);
  await cx.settle();
  assert.ok(!calls.exec.some((c) => c[1][1] === 'answer'), `前のフォルダの行の答えを呼んだ: ${JSON.stringify(calls.exec.filter((c) => c[1][1] === 'answer'))}`);
});

await check('waiting: 同じ課題に開いた判断の問いが 2 つあっても、行と押せる要素の id はぶつからず、押した行の問いに答える（ADR-0042 受け入れ条件 18）', async () => {
  const second = { ...SAMPLE_WAITING.items[1], question: 'S-0030#2',
    ask: { ...SAMPLE_WAITING.items[1].ask, question: '列の名前を日本語にするか', options: [{ label: '日本語', pick: true }, { label: '英語' }] } };
  const sample = { ...SAMPLE_WAITING, items: [SAMPLE_WAITING.items[1], second] };
  const { v, calls, draw, cx } = await waitingPane(json(sample));
  const click = clickOn(cx);
  const heads = walk(draw()).filter((n) => /^waiting-head-/.test(String(last(n, 'id') ?? '')));
  assert.equal(heads.length, 2);
  // Open only the second row.
  click(heads[1]);
  let tree = draw();
  const opened = walk(tree).filter((n) => /^waiting-detail-/.test(String(last(n, 'id') ?? '')));
  assert.equal(opened.length, 1, `1 つ押して ${opened.length} 行が開いた`);
  v.open = new Set([...v.open, ...walk(tree).filter((n) => /^waiting-head-/.test(String(last(n, 'id') ?? ''))).map((n) => String(last(n, 'id')).replace(/^waiting-head-/, ''))]);
  tree = draw();
  const ids = walk(tree).map((n) => last(n, 'id')).filter((id) => typeof id === 'string');
  const dup = ids.filter((id, k) => ids.indexOf(id) !== k);
  assert.deepEqual(dup, [], 'id がぶつかった');
  // Pick and answer on the second question's row: the second question is answered.
  const opts = walk(tree).filter((n) => /^waiting-option-/.test(String(last(n, 'id') ?? '')) && textOf(n).includes('2. 英語'));
  assert.equal(opts.length, 1);
  click(opts[0]);
  const buttons = walk(draw()).filter((n) => /^waiting-answer-/.test(String(last(n, 'id') ?? '')) && args(n, 'on_click').length > 0);
  assert.equal(buttons.length, 1, '選んでいない問いにもボタンが出た');
  click(buttons[0]);
  await cx.settle();
  assert.deepEqual(calls.exec.filter((c) => c[1][1] === 'answer').map((c) => c[1]), [['waiting', 'answer', 'S-0030#2', '--option', '2']]);
});

await check('waiting: フォーカスが別のフォルダへ移った直後、読み直す前に前の行のボタンや選択肢を押しても andon waiting answer を呼ばない（ADR-0042 受け入れ条件 18）', async () => {
  const { calls, draw, cx, here } = await waitingPane(json(SAMPLE_WAITING));
  const click = clickOn(cx);
  click(byId(draw(), 'waiting-head-S-0030-1'));
  const option = byId(draw(), 'waiting-option-S-0030-1-1');
  click(byId(draw(), 'waiting-option-S-0030-1-0'));
  const stale = byId(draw(), 'waiting-answer-S-0030-1');
  // The focus moves; no refresh and no draw has run yet.
  here.cwd = '/srv/cell/projects/other-site';
  click(option);
  click(stale);
  await cx.settle();
  assert.ok(!calls.exec.some((c) => c[1][1] === 'answer'), `移る前のフォルダの問いに答えた: ${JSON.stringify(calls.exec.filter((c) => c[1][1] === 'answer'))}`);
  // Back in the folder it was read from, the same button answers: the check looks at the place, not at anything else.
  here.cwd = '/srv/cell/projects/sample-site';
  click(stale);
  await cx.settle();
  assert.deepEqual(calls.exec.filter((c) => c[1][1] === 'answer').map((c) => c[1]), [['waiting', 'answer', 'S-0030#1', '--option', '1']], '選んだ選択肢が移った間に変わったか、戻っても答えない');
});

// The andon layout as shipped: the waiting block sits in the right panel's stack.
const ANDON_LAYOUT = JSON.parse(await readFile(`${HOST}/layouts/andon.json`, 'utf8'));
const escape = (tree, cx, key = 'escape', modifiers = {}) => { const [fn] = args(byId(tree, 'waiting'), 'on_key_down').at(-1); fn({ key, modifiers }, cx); };

await check('waiting: 見出しの閉じるボタンと Esc で右の panel を閉じる（layout.hide panel）。キーボードを持っていれば先に左へ渡す。ほかのキーや修飾つきの Esc では閉じない', async () => {
  const { v, calls, draw, cx, here } = await waitingPane(json(SAMPLE_WAITING), { tree: ANDON_LAYOUT });
  const click = clickOn(cx);
  let tree = draw();
  const close = byId(tree, 'waiting-close');
  assert.ok(close, '見出しに閉じるボタンが無い');
  assert.ok(walk(close).some((n) => n.file === 'mods/workspace-chrome/x.svg'), '閉じるボタンが x の印でない');
  assert.ok(!byId(tree, 'waiting-keys'), 'キーボードを持たないのにキーの案内がある');
  click(close);
  assert.deepEqual(calls.run, [['layout.hide', { id: 'panel' }]], `閉じるボタン: ${JSON.stringify(calls.run)}`);
  // Esc while the pane holds the keyboard: the keyboard goes left first, then the panel hides.
  calls.run.length = 0;
  here.focused = true;
  tree = draw();
  assert.deepEqual(textOf(byId(tree, 'waiting-keys')), ['Esc close'], 'キーボードを持つ間のキーの案内');
  let stopped = 0;
  escape(tree, { ...cx, stop_propagation() { stopped++; } });
  assert.deepEqual(calls.run, [['pane.go', { direction: 'left' }], ['layout.hide', { id: 'panel' }]], `Esc: ${JSON.stringify(calls.run)}`);
  assert.equal(stopped, 1, 'Esc を自分で受けたのに止めていない');
  calls.run.length = 0;
  escape(tree, cx, 'j');
  escape(tree, cx, 'escape', { control: true });
  escape(tree, cx, 'escape', { alt: true });
  escape(tree, cx, 'escape', { platform: true });
  escape(tree, cx, 'enter');
  assert.deepEqual(calls.run, [], `Esc でないキーで閉じた: ${JSON.stringify(calls.run)}`);
  // Herdr calls a View's close(cx) as cleanup when the block goes or the app quits: that must not hide the panel.
  await v.close?.(cx);
  assert.deepEqual(calls.run, [], `後片付けの close(cx) で panel を閉じた: ${JSON.stringify(calls.run)}`);
});

await check('waiting: 画面がキーボードを持つ間は、フォーカスした pane の場所が変わって見えても読む場所を変えず、開いた行と選んだ選択肢を残して答えられる', async () => {
  const { v, calls, draw, cx, here } = await waitingPane(json(SAMPLE_WAITING), { tree: ANDON_LAYOUT });
  const click = clickOn(cx);
  click(byId(draw(), 'waiting-head-S-0030-1'));
  click(byId(draw(), 'waiting-option-S-0030-1-1'));
  // A click takes the keyboard; the focused pane is then reported elsewhere.
  here.focused = true;
  here.cwd = '/srv/cell';
  v.refresh(cx);
  await cx.settle();
  let tree = draw();
  assert.ok(byId(tree, 'waiting-detail-S-0030-1'), 'キーボードを取ったら開いた行が閉じた');
  click(byId(tree, 'waiting-answer-S-0030-1'));
  await cx.settle();
  assert.deepEqual(calls.exec.filter((c) => c[1][0] === 'waiting').map((c) => c[2].cwd), Array(calls.exec.filter((c) => c[1][0] === 'waiting').length).fill('/srv/cell/projects/sample-site'), '読む場所か答える場所が移った');
  assert.ok(byId(draw(), 'waiting-answered-S-0030-1'), 'キーボードを持つ間に答えられない');
  // The keyboard back on a pane: the place follows the focus again.
  here.focused = false;
  draw();
  await cx.settle();
  assert.equal(calls.exec.at(-1)[2].cwd, '/srv/cell', 'キーボードを返したあとも前の場所を読む');
  assert.ok(!byId(draw(), 'waiting-detail-S-0030-1'), '場所が変わったのに開いた行が残った');
});

await check('waiting: panel の中に置かれていないとき（layout が読めない・panel の外に置いた）は閉じるボタンを出さず、Esc でも何も打たない', async () => {
  const outside = { id: 'root', type: 'row', children: [{ id: 'panel', type: 'column', children: [{ id: 'files', type: 'block', content: { mod: 'files-plus' } }] },
    { id: 'waiting', type: 'block', content: { mod: 'waiting' } }] };
  for (const tree of [null, outside]) {
    const { calls, draw, cx, here } = await waitingPane(json(SAMPLE_WAITING), { tree });
    here.focused = true;
    const drawn = draw();
    assert.ok(!byId(drawn, 'waiting-close') && !byId(drawn, 'waiting-keys'), `panel の外で閉じる口がある: ${JSON.stringify(tree)?.slice(0, 60)}`);
    escape(drawn, cx);
    assert.deepEqual(calls.run, [], 'panel の外で Esc が何かを打った');
  }
  // The same check finds the panel where it is: the shipped layout has the block in it.
  const shipped = (await waitingPane(json(SAMPLE_WAITING), { tree: ANDON_LAYOUT })).draw();
  assert.ok(byId(shipped, 'waiting-close'), 'panel の中の block を拾う式が何も見ていない');
});

await check('waiting: pane.go が渡す focus でキーボードを取る', async () => {
  const { calls, cx } = await waitingPane(json(SAMPLE_WAITING), { commands: ['focus'] });
  await cx.settle();
  await new Promise((r) => setTimeout(r, 0));
  assert.equal(calls.focus, 1, 'focus でキーボードを取らない');
  const none = await waitingPane(json(SAMPLE_WAITING), { commands: ['waiting.other'] });
  await new Promise((r) => setTimeout(r, 0));
  assert.equal(none.calls.focus, 0, 'focus でない command でキーボードを取った');
});

await check('waiting: 閉じて開き直しても、開いた行・選んだ選択肢・答えている途中の操作が残り、読み直しのあとも壊れない', async () => {
  let answered = false;
  const { v, calls, draw, cx } = await waitingPane(() => json(answered ? { ...SAMPLE_WAITING, items: SAMPLE_WAITING.items.filter((i) => i.id !== 'S-0030') } : SAMPLE_WAITING), { tree: ANDON_LAYOUT });
  const click = clickOn(cx);
  click(byId(draw(), 'waiting-head-S-0021'));
  click(byId(draw(), 'waiting-head-S-0030-1'));
  click(byId(draw(), 'waiting-option-S-0030-1-1'));
  click(byId(draw(), 'waiting-close'));
  // Closed: the copy stays alive and reads on its timer; shown again, the same copy draws.
  v.refresh(cx);
  await cx.settle();
  let tree = draw();
  assert.ok(byId(tree, 'waiting-detail-S-0021') && byId(tree, 'waiting-detail-S-0030-1'), '閉じて読み直したら開いた行が閉じた');
  assert.deepEqual(textOf(byId(tree, 'waiting-answer-S-0030-1')), ['Answer "Excel も"'], '閉じて読み直したら選んだ選択肢が消えた');
  // An answer pressed just before closing finishes while closed.
  click(byId(tree, 'waiting-answer-S-0030-1'));
  click(byId(draw(), 'waiting-close'));
  await cx.settle();
  assert.deepEqual(textOf(byId(draw(), 'waiting-answered-S-0030-1')), ['· Answered: Excel も'], '閉じている間に終わった答えが出ない');
  assert.equal(calls.exec.filter((c) => c[1][1] === 'answer').length, 1);
  // The next read no longer lists it: the row leaves, the other open row stays.
  answered = true;
  v.refresh(cx);
  await cx.settle();
  tree = draw();
  assert.ok(!byId(tree, 'waiting-row-S-0030-1') && byId(tree, 'waiting-detail-S-0021'), '答えた行が残ったか、ほかの開いた行が閉じた');
  assert.deepEqual(calls.run.filter((r) => r[0] === 'layout.hide').length, 2);
});

// A task row carries the brief as steps and its web links (contract.md §25 items[].steps and items[].links).
const TASK_STEPS = { kind: 'task', id: 'S-0033', title: 'ruleset に andon/gate を足す', since: '2026-11-21T08:00:00Z',
  reason: 'repo の ruleset を変えるのは repo の管理者のオーナーにしかできない',
  steps: '手順:\n1. https://github.com/example/sample-site/settings/rules/123 を開き、andon/gate を足す。\n\n終わった見え方: マージの欄が andon/gate を待つ。',
  links: ['https://github.com/example/sample-site/settings/rules/123', 'javascript:alert(1)', 'https://example.com/b'], holds: [] };

await check('waiting: 手作業の行を開くと依頼書の手順を行ごとに出し、リンクを押すとブラウザで開く（http(s) だけ）。手順もリンクも無い手作業の行も描ける', async () => {
  const { v, calls, draw, cx } = await waitingPane(json({ ...SAMPLE_WAITING, items: [...SAMPLE_WAITING.items, TASK_STEPS] }));
  v.toggle('S-0033');
  v.toggle('S-0031');
  const tree = draw();
  const detail = byId(tree, 'waiting-detail-S-0033');
  assert.ok(detail, '手作業の行が開かない');
  const said = textOf(detail);
  for (const want of [TASK_STEPS.reason, 'Steps', '手順:', '1. https://github.com/example/sample-site/settings/rules/123 を開き、andon/gate を足す。',
    '終わった見え方: マージの欄が andon/gate を待つ。', 'Links']) assert.ok(said.includes(want), `${want} が無い: ${said}`);
  assert.deepEqual(textOf(byId(tree, 'waiting-steps-S-0033')).length, 4, '手順を行ごとに出さない（空の行も 1 行）');
  // Only the http(s) links are drawn, in the output's order.
  const links = walk(detail).filter((n) => /^waiting-link-/.test(String(last(n, 'id') ?? '')));
  assert.deepEqual(links.map((n) => textOf(n)[0]), ['https://github.com/example/sample-site/settings/rules/123', 'https://example.com/b'], 'http(s) でないリンクを出したか、並びが違う');
  clickOn(cx)(links[1]);
  assert.deepEqual(calls.exec.at(-1), ['xdg-open', ['https://example.com/b'], { cwd: undefined, on: null }], 'リンクを押してもブラウザで開かない');
  // A task row without steps or links (no brief, an older andon): the reason only.
  const bare = byId(tree, 'waiting-detail-S-0031');
  assert.ok(bare, '手順の無い手作業の行が開かない');
  assert.ok(!byId(tree, 'waiting-steps-S-0031') && !walk(bare).some((n) => /^waiting-link-/.test(String(last(n, 'id') ?? ''))), '手順の無い行に手順かリンクを出した');
  assert.ok(!textOf(bare).includes('Steps') && !textOf(bare).includes('Links'), '手順の無い行に見出しを出した');
  // Steps and links stay off rows that are not tasks.
  const merge = { ...SAMPLE_WAITING.items[0], steps: 'x', links: ['https://example.com/x'] };
  const other = await waitingPane(json({ ...SAMPLE_WAITING, items: [merge] }));
  other.v.toggle('S-0021');
  assert.ok(!byId(other.draw(), 'waiting-steps-S-0021'), 'マージの依頼の行に手順を出した');
});

// What the two mods run (ADR-0042 acceptance 12): the first argument of every exec( call, in order.
function execTargets(src) {
  const out = [];
  const re = /(?<![.\w])exec\(/g;
  for (let m; (m = re.exec(src));) {
    let i = m.index + 5, depth = 0, quote = null, s = '';
    for (; i < src.length; i++) {
      const c = src[i];
      if (quote) { s += c; if (c === '\\') s += src[++i]; else if (c === quote) quote = null; continue; }
      if (c === '"' || c === "'" || c === '`') { quote = c; s += c; continue; }
      if ('([{'.includes(c)) depth++;
      if (')]}'.includes(c)) { if (depth === 0) break; depth--; }
      if (c === ',' && depth === 0) break;
      s += c;
    }
    out.push(s.trim());
  }
  return out;
}
const OPENER = 'platform === "windows" ? "explorer.exe" : platform === "macos" ? "open" : "xdg-open"';

await check('kanban-board と waiting が呼ぶ command は決まった一覧のまま。kanban を書く command とネットワークが無く、waiting が呼ぶのは andon waiting list --json と andon waiting answer と PR を開くものだけ（ADR-0042 受け入れ条件 12・18）', async () => {
  const board = await readFile(`${HOST}/kanban-board/main.js`, 'utf8');
  const waiting = await readFile(`${HOST}/waiting/main.js`, 'utf8');
  // ADR-0059 決めたこと 12 (acceptance 12): the list of ADR-0042 acceptance 12 with andon issue board and andon issue history added.
  assert.deepEqual(execTargets(board), ['"powershell"', '"andon"', OPENER, '"sh"', '"sh"', '"git"', '"sh"', '"andon"', '"andon"', '"ls"'], 'kanban-board の exec の呼び先が変わった');
  assert.equal(board.split('exec("andon", ["issue", "board", "--json", "--since", since, ...projectArgs(root)],').length, 2, 'kanban-board の andon issue board の引数が決まった形でない');
  assert.equal(board.split('exec("andon", ["issue", "history", "--json", "--limit", String(limit), ...text, ...projectArgs(root)],').length, 2, 'kanban-board の andon issue history の引数が決まった形でない');
  // ADR-0081 acceptance 8 and decision 5: andon task handoff, and the sweep's list and answer with --project.
  assert.deepEqual(execTargets(waiting), ['"andon"', OPENER, '"andon"', '"andon"', '"andon"', '"andon"'], 'waiting の exec の呼び先が変わった');
  assert.equal(waiting.split('exec("andon", ["waiting", "list", "--json"],').length, 2, 'andon waiting list の引数が決まった形でない');
  assert.equal(waiting.split('exec("andon", ["waiting", "list", "--json", "--project", p.project],').length, 2, '捌く画面の andon waiting list の引数が決まった形でない');
  assert.equal(waiting.split('exec("andon", ["task", "handoff", id, "--project", project],').length, 2, 'andon task handoff の引数が決まった形でない');
  assert.equal(board.split('exec("andon", ["waiting", "list", "--json"],').length, 2, 'kanban-board の andon waiting list の引数が決まった形でない');
  // The one way to write: andon waiting answer with the question and the option's number, nothing else.
  assert.equal(waiting.split('exec("andon", ["waiting", "answer", q, "--option", String(n + 1)],').length, 2, 'andon waiting answer の引数が決まった形でない');
  assert.equal(waiting.split('exec("andon", ["waiting", "answer", r.item.question, "--option", String(n + 1), "--project", r.pair.project],').length, 2, '捌く画面の andon waiting answer の引数が決まった形でない');
  // The extraction finds a call it should: a new exec in a copy changes the list.
  assert.deepEqual(execTargets(`${waiting}\nexec("kanban", ["done"]);`).at(-1), '"kanban"', '呼び先を拾う式が何も見ていない');
  for (const [name, src] of [['kanban-board', board], ['waiting', waiting]]) {
    assert.doesNotMatch(src, /\bfetch\(|WebSocket|XMLHttpRequest|writeTextFile|\bhc\(/, `${name} がネットワークか書く口を使う`);
  }
  assert.match('x = fetch(url)', /\bfetch\(|WebSocket/, '否定の式が当たらない');
  const readme = await readFile(`${HOST}/waiting/README.md`, 'utf8');
  assert.match(readme, /^## What it runs$/m, 'README に What it runs の表が無い');
  assert.match(readme, /\| `exec\("andon", \["waiting", "list", "--json"\], \{cwd, on\}\)` \|/, 'README の表に andon waiting list の行が無い');
  assert.match(readme, /\| `exec\("andon", \["waiting", "answer", question, "--option", n\], \{cwd, on\}\)` \|/, 'README の表に andon waiting answer の行が無い');
});

await check('レイアウト andon: 右のパネルの stack に waiting の block があり、inbox の見出しのボタンがパネルを出して waiting を選ぶ（ADR-0042 決めたこと 12）', async () => {
  const layout = JSON.parse(await readFile(`${HOST}/layouts/andon.json`, 'utf8'));
  const nodes = [];
  const walkLayout = (n) => { nodes.push(n); (n.children ?? []).forEach(walkLayout); };
  walkLayout(layout);
  const node = (id) => nodes.find((n) => n.id === id);
  const stack = node('panel-body');
  assert.equal(stack?.type, 'stack');
  assert.deepEqual(stack.children.map((c) => c.id), ['files', 'changes', 'waiting']);
  assert.deepEqual(node('waiting').content, { mod: 'waiting' });
  assert.equal(stack.active, 'files', '開いたときの画面を変えた');
  const { v, calls } = await inbox({ terms: [] }, recordingUi(), THEME);
  const tree = v.render({});
  const button = byId(tree, 'fq-waiting');
  assert.ok(button, 'inbox の見出しに waiting のボタンが無い');
  args(button, 'on_click').at(-1)[0]({}, { notify() {} });
  const ns = await load(`${HOST}/inbox`, { machines: () => [], setAgentOrder: () => {}, nextCommand: () => null, shared: () => ({}), setShared: () => {} });
  assert.deepEqual(calls.run, [['layout.show', { id: 'panel' }], ['layout.select', { stack: 'panel-body', child: 'waiting' }]]);
  assert.deepEqual(fromMod(ns.PANEL), { column: node('panel').id, stack: stack.id, child: node('waiting').id }, 'ボタンの向き先がレイアウトに無い');
  assert.ok(!textOf(button).some((x) => /\d/.test(x)), 'ボタンに件数を出した');
});

// 守る決定: ADR-0081 決めたこと 3・ADR-0081 決めたこと 4・ADR-0081 決めたこと 5・ADR-0081 決めたこと 6・ADR-0081 決めたこと 8・
// ADR-0081 決めたこと 9（mod の写す口）。
// The sweep (ADR-0081 decisions 3 to 9, acceptance 1 to 8): the waiting mod opened as an overlay, against a fake
// cell. `lists` answers `andon waiting list --json --project <slug>` per project (a reply, or a function of the
// read's count for that project), `answer` and `handoff` answer the other two commands.
const okRun = (stdout = '') => ({ code: 0, stdout, stderr: '' });
const listOf = (project, items) => json({ version: 1, at: '2026-12-12T10:00:00Z', project, slots: { limit: 4, working: 1, waiting: 0, free: 3 }, items });
const decide = (id, n, ask, extra = {}) => ({ kind: 'decision', id, title: `title of ${id}`, since: '2026-12-10T10:00:00Z', question: `${id}#${n}`,
  ask: { kind: 'business', question: `question of ${id}`, options: [{ label: `yes ${id}`, pick: true }, { label: `no ${id}` }], ...ask }, answerable: true, holds: [], ...extra });
const later = (item, why = 'not urgent') => ({ ...item, call: false, later: why });
const sweepCos = (address, project) => ({ address, state: 'live', labels: { project, role: 'chief-of-staff' } });
// A call that answers when the test says: `deferred()` gives { promise, resolve }.
const deferred = () => { let resolve; const promise = new Promise((r) => { resolve = r; }); return { promise, resolve }; };
const tick = () => new Promise((r) => setTimeout(r, 5));
async function sweepCell({ terms, lists, answer = () => okRun('answered\n'), handoff = () => okRun('handoff text\n'), settleMs = 0, clipboard = 'what you copied', opener = null }) {
  // after: [ms, fn] for every cx.timer.after; clip: what was written; clipNow: what the clipboard holds.
  const calls = { exec: [], run: [], closed: [], clip: [], every: 0, after: [], clipNow: clipboard, timeouts: 0 };
  const reads = {};
  const ns = await load(`${HOST}/waiting`, {
    props: () => ({ overlay: 'ov-1' }), closeOverlay: (id) => calls.closed.push(id), layout: () => null, nextCommand: () => new Promise(() => {}),
    spaces: () => [], panes: () => [], focused: () => null, terminals: () => terms, theme: () => THEME, window: () => ({ platform: 'linux' }),
    run: (cmd, a) => calls.run.push([cmd, fromMod(a)]),
    exec: async (cmd, a, opts = {}) => {
      const got = fromMod(a);
      calls.exec.push([cmd, got, { cwd: opts.cwd ?? null, on: opts.on ?? null }]);
      if (opener && ['explorer.exe', 'xdg-open', 'open'].includes(cmd)) return opener(cmd, got);
      if (cmd !== 'andon') return okRun();
      if (got[0] === 'waiting' && got[1] === 'list') {
        const project = got[got.indexOf('--project') + 1];
        reads[project] = (reads[project] ?? 0) + 1;
        const r = lists[project];
        return typeof r === 'function' ? r(reads[project]) : r;
      }
      if (got[1] === 'answer') return answer(got);
      if (got[0] === 'task') return handoff(got);
      return { code: 99, stdout: '', stderr: 'unknown' };
    },
  }, recordingUi(), {
    // A read on the clock outside cx.timer is counted too.
    setTimeout: (...a) => { calls.timeouts++; return setTimeout(...a); }, setInterval: () => { calls.timeouts++; return 0; },
  });
  ns.SWEEP.settleMs = settleMs;
  const v = new ns.default();
  let pending = [];
  const cx = { spawn: (fn) => pending.push(fn(cx)), notify: () => {}, stop_propagation() {},
    write_to_clipboard: (s) => { calls.clip.push(s); calls.clipNow = s; }, read_from_clipboard: () => calls.clipNow,
    timer: { every() { calls.every++; }, after(ms, fn) { calls.after.push([ms, fn]); } },
    focus_handle: () => ({ focus() {}, is_focused: () => true }) };
  // Waits for what was spawned, but not for a call the test holds (a deferred, or one that never answers).
  const settle = async () => {
    for (let n = 0; n < 20 && pending.length; n++) { const p = pending; pending = []; await Promise.race([Promise.all(p), new Promise((r) => setTimeout(r, 20))]); }
  };
  v.init({}, cx);
  await settle();
  const draw = () => v.render(cx);
  const key = async (k) => { const [fn] = args(byId(draw(), 'sweep'), 'on_key_down').at(-1); fn({ key: k, modifiers: {} }, cx); await settle(); };
  const title = () => textOf(byId(draw(), 'sweep-title') ?? { kids: [], calls: [] })[0] ?? null;
  const answers = () => calls.exec.filter((c) => c[1][0] === 'waiting' && c[1][1] === 'answer');
  const listCalls = () => calls.exec.filter((c) => c[1][0] === 'waiting' && c[1][1] === 'list');
  return { v, ns, cx, calls, draw, key, title, answers, listCalls, settle };
}
// Two projects on two machines, one that can't be read, and one whose name andon doesn't take; their
// Chief of Staff terminals listed out of order. The reserved merge that doesn't call is not shown.
const SWEEP_TERMS = [sweepCos('m2/t5', 'beta'), sweepCos('t9', 'gamma'), sweepCos('t1', 'alpha'), sweepCos('t7', 'Bad Name'),
  { address: 't8', state: 'live', labels: { project: 'delta', role: 'chief-engineer' } }];
const SWEEP_ALPHA = [
  decide('A-0001', 1),
  { kind: 'merge', id: 'A-0002', title: 'title of A-0002', since: '2026-12-10T10:00:00Z', question: 'A-0002#1', pr: 'https://github.com/example/sample-site/pull/7', call: false, reserved: { at: '2026-12-11T00:00:00Z', waiting: 'checks' }, holds: [] },
  { kind: 'merge', id: 'A-0004', title: 'title of A-0004', since: '2026-12-10T10:00:00Z', question: 'A-0004#1', pr: 'https://github.com/example/sample-site/pull/8', reason: 'tier C', holds: [] },
  later({ kind: 'task', id: 'A-0003', title: 'title of A-0003', since: '2026-12-01T10:00:00Z', steps: 'run it', links: ['https://example.com/a'], holds: [] }),
  later(decide('A-0005', 2, { kind: 'irreversible' }, { answerable: false })),
];
const SWEEP_BETA = [decide('B-0001', 1, { kind: 'users' }), later(decide('B-0002', 3, { kind: 'promise' }))];
const SWEEP_LISTS = { alpha: listOf('alpha', SWEEP_ALPHA), beta: listOf('beta', SWEEP_BETA), gamma: { code: 1, stdout: '', stderr: 'andon waiting list: kanban が見つからない\nmore' } };
const sweepOrder = async (s) => {
  const seen = [];
  for (let n = 0; n < 20 && s.title(); n++) { seen.push(s.title()); await s.key('right'); }
  return seen;
};

await check('waiting: mod.json が overlay（ダイアログ）と palette（mod.open waiting）を持ち、overlay の写しは捌く画面を、レイアウトの写しはペインを描く。ペインの見出しのボタンが捌く画面を開く（ADR-0081 受け入れ条件 1）', async () => {
  const mod = JSON.parse(await readFile(`${HOST}/waiting/mod.json`, 'utf8'));
  assert.equal(mod.overlay?.kind, 'dialog', 'mod.json の overlay がダイアログでない');
  assert.ok(mod.overlay.width > 0 && mod.overlay.width <= 1 && mod.overlay.height > 0 && mod.overlay.height <= 1, 'overlay の幅と高さがウィンドウに対する割合でない');
  assert.deepEqual(mod.palette?.map((p) => [p.command, p.args]), [['mod.open', { name: 'waiting' }]], 'palette に mod.open waiting の項目が 1 つでない');
  assert.ok(typeof mod.palette[0].title === 'string' && mod.palette[0].title.length > 0, 'palette の項目に title が無い');
  const s = await sweepCell({ terms: SWEEP_TERMS, lists: SWEEP_LISTS });
  const sweep = s.draw();
  assert.ok(byId(sweep, 'sweep') && !byId(sweep, 'waiting'), 'overlay の写しが捌く画面を描かない');
  // The pane: the layout's copy (no overlay in props).
  const pane = await waitingPane(json(SAMPLE_WAITING));
  const tree = pane.draw();
  assert.ok(byId(tree, 'waiting') && !byId(tree, 'sweep'), 'レイアウトの写しがペインを描かない');
  const button = byId(tree, 'waiting-sweep');
  assert.ok(button, 'ペインの見出しに捌く画面を開くボタンが無い');
  clickOn(pane.cx)(button);
  assert.deepEqual(pane.calls.run.at(-1), ['mod.open', { name: 'waiting' }], 'ボタンが捌く画面を開かない');
  // Before anything was read (no folder in view), the button is there too.
  const bare = await waitingPane(json(SAMPLE_WAITING), { cwd: null });
  assert.ok(byId(bare.draw(), 'waiting-note') && byId(bare.draw(), 'waiting-sweep'), 'フォルダが無いときに捌く画面を開くボタンが無い');
});

await check('waiting: 捌く画面は Chief of Staff の組ごとに読み、呼んでいる行を組の順に、そのあと置いてある行を組の順に、出力の順のまま並べる。呼ばない予約済みのマージは出さず、読めなかった組は最初の画面に 1 行で出す（ADR-0081 受け入れ条件 2）', async () => {
  const s = await sweepCell({ terms: SWEEP_TERMS, lists: SWEEP_LISTS });
  assert.deepEqual(s.listCalls().map((c) => [c[1].join(' '), c[2].on]).sort(), [
    ['waiting list --json --project alpha', null], ['waiting list --json --project beta', 'm2'], ['waiting list --json --project gamma', null]], '組ごとの読みが違う');
  const first = s.draw();
  const lost = walk(first).filter((n) => /^sweep-lost-/.test(String(last(n, 'id') ?? ''))).map((n) => textOf(n)[0]);
  assert.equal(lost.length, 2, `読めなかった組の行が 2 つでない: ${lost}`);
  assert.match(lost[0], /^Can't read Bad Name: the project's name isn't one andon takes$/);
  assert.match(lost[1], /^Can't read gamma: andon waiting list failed: andon waiting list: kanban が見つからない$/);
  assert.ok(lost.every((l) => !l.includes('\n')), '理由が 2 行ある');
  assert.deepEqual(await sweepOrder(s), ['alpha · A-0001 title of A-0001', 'alpha · A-0004 title of A-0004', 'beta · B-0001 title of B-0001',
    'alpha · A-0003 title of A-0003', 'alpha · A-0005 title of A-0005', 'beta · B-0002 title of B-0002'], '並びが違う');
  assert.match(textOf(byId(s.draw(), 'sweep-done'))[0], /^All 6 seen: 0 answered, 0 skipped/, '回り終えた画面が無い');
  // The line where what is left for later begins, on the first later row only.
  await s.key('left'); await s.key('left'); await s.key('left');
  assert.equal(s.title(), 'alpha · A-0003 title of A-0003');
  assert.ok(byId(s.draw(), 'sweep-later-start') && byId(s.draw(), 'sweep-later'), '置いてあるものの境の行か置いた理由が無い');
  await s.key('left');
  assert.ok(!byId(s.draw(), 'sweep-later-start'), '呼んでいる行に境の行を出した');
  assert.ok(!byId(s.draw(), 'sweep-lost-0'), '最初の画面でないのに読めなかった組の行を出した');
});

await check('waiting: 捌く画面の答えられる判断は Enter 1 回では呼ばず、2 回で推奨の番号を、数字のあとの Enter でその番号を、その行のプロジェクトとマシンで 1 回だけ呼ぶ。users の問いは Enter では選ばない（ADR-0081 受け入れ条件 3）', async () => {
  const s = await sweepCell({ terms: SWEEP_TERMS, lists: SWEEP_LISTS });
  assert.equal(s.title(), 'alpha · A-0001 title of A-0001');
  await s.key('enter');
  assert.equal(s.answers().length, 0, 'Enter 1 回で呼んだ');
  assert.equal(args(byId(s.draw(), 'sweep-option-0'), 'bg').length, 1, 'Enter で推奨の選択肢を選ばない');
  await s.key('enter');
  assert.deepEqual(s.answers(), [['andon', ['waiting', 'answer', 'A-0001#1', '--option', '1', '--project', 'alpha'], { cwd: null, on: null }]]);
  assert.equal(s.title(), 'alpha · A-0004 title of A-0004', '答えたあと次の行へ進まない');
  // The users question: Enter picks nothing, however often; a digit then Enter answers with that number.
  await s.key('right');
  assert.equal(s.title(), 'beta · B-0001 title of B-0001');
  for (let n = 0; n < 3; n++) await s.key('enter');
  assert.equal(s.answers().length, 1, 'users の問いで Enter が呼んだ');
  assert.ok(walk(s.draw()).every((n) => !/^sweep-option-/.test(String(last(n, 'id') ?? '')) || args(n, 'bg').length === 0), 'users の問いで Enter が選んだ');
  await s.key('1');
  assert.equal(s.answers().length, 1, '数字だけで呼んだ');
  await s.key('enter');
  assert.deepEqual(s.answers().at(-1), ['andon', ['waiting', 'answer', 'B-0001#1', '--option', '1', '--project', 'beta'], { cwd: null, on: 'm2' }]);
  // A digit then Enter, on a later row of the other machine.
  await s.key('right'); await s.key('right');
  assert.equal(s.title(), 'beta · B-0002 title of B-0002');
  await s.key('2'); await s.key('enter');
  assert.deepEqual(s.answers().at(-1), ['andon', ['waiting', 'answer', 'B-0002#3', '--option', '2', '--project', 'beta'], { cwd: null, on: 'm2' }]);
  assert.equal(s.answers().length, 3, '1 回の Enter で 2 度呼んだ');
  // A digit past the options picks nothing.
  const t = await sweepCell({ terms: [sweepCos('t1', 'alpha')], lists: { alpha: listOf('alpha', [decide('A-0001', 1)]) } });
  await t.key('9'); await t.key('enter');
  assert.equal(t.answers().length, 0, '無い番号のあとの Enter が呼んだ');
});

await check('waiting: 答えが通ると次の行へ進み、進んだ直後の Enter と数字は何も選ばず呼ばない。待つ長さを過ぎると選べる（ADR-0081 受け入れ条件 4）', async () => {
  const s = await sweepCell({ terms: [sweepCos('t1', 'alpha')], lists: { alpha: listOf('alpha', [decide('A-0001', 1), decide('A-0006', 1)]) } });
  assert.equal(s.ns.SWEEP.settleMs, 0, '検査が待つ長さを差し替えられない');
  await s.key('enter'); await s.key('enter');
  assert.equal(s.title(), 'alpha · A-0006 title of A-0006');
  s.ns.SWEEP.settleMs = 60 * 60 * 1000;
  await s.key('enter'); await s.key('1'); await s.key('enter');
  assert.equal(s.answers().length, 1, '進んだ直後のキーで呼んだ');
  assert.ok(walk(s.draw()).every((n) => !/^sweep-option-/.test(String(last(n, 'id') ?? '')) || args(n, 'bg').length === 0), '進んだ直後のキーで選んだ');
  s.ns.SWEEP.settleMs = 0;
  await s.key('enter');
  assert.equal(s.answers().length, 1, '待ったあとの Enter 1 回で呼んだ');
  await s.key('enter');
  assert.deepEqual(s.answers().at(-1)[1], ['waiting', 'answer', 'A-0006#1', '--option', '1', '--project', 'alpha'], '待ったあとに選べない');
  // The shipped length.
  const fresh = await load(`${HOST}/waiting`, { props: () => null, nextCommand: () => null });
  assert.equal(fresh.SWEEP.settleMs, 700, '待つ長さの既定が 0.7 秒でない');
});

await check('waiting: 捌く画面で command が断ると理由を 1 行で出して進まない。答えた行と、読み直した出力から消えた行では Enter が呼ばない（ADR-0081 受け入れ条件 5）', async () => {
  let refuse = true;
  const items = [decide('A-0001', 1), decide('A-0006', 1), decide('A-0007', 1)];
  const s = await sweepCell({ terms: [sweepCos('t1', 'alpha')],
    lists: { alpha: (n) => listOf('alpha', n === 1 ? items : [items[2]]) },
    answer: () => (refuse ? { code: 1, stdout: '', stderr: 'andon waiting answer: A-0001#1 はもう答えてある\nmore' } : okRun('answered\n')) });
  await s.key('enter'); await s.key('enter');
  assert.equal(s.answers().length, 1);
  const failed = textOf(byId(s.draw(), 'sweep-failed'));
  assert.deepEqual(failed, ['Not answered: andon waiting answer: A-0001#1 はもう答えてある'], `断った理由が 1 行で出ない: ${failed}`);
  assert.equal(s.title(), 'alpha · A-0001 title of A-0001', '断られたのに次の行へ進んだ');
  refuse = false;
  await s.key('enter');
  assert.equal(s.answers().length, 2);
  assert.equal(s.title(), 'alpha · A-0006 title of A-0006');
  // The pair was read again: A-0006 left the list (answered elsewhere). Enter there runs nothing.
  await s.key('enter'); await s.key('enter'); await s.key('1'); await s.key('enter');
  assert.equal(s.answers().length, 2, '読み直した出力から消えた行で呼んだ');
  assert.match(textOf(byId(s.draw(), 'sweep-state'))[0], /^No longer waiting/, '消えた行が答え済みとして残らない');
  // Back on the row answered here: what was answered, and no second answer.
  await s.key('left');
  assert.equal(s.title(), 'alpha · A-0001 title of A-0001');
  assert.deepEqual(textOf(byId(s.draw(), 'sweep-state')), ['Answered: yes A-0001'], '答えた行で何と答えたかが出ない');
  await s.key('enter'); await s.key('enter'); await s.key('2'); await s.key('enter');
  assert.equal(s.answers().length, 2, '答えた行でもう一度呼んだ');
});

await check('waiting: 捌く画面の答えられない判断・手作業・マージの行では Enter と数字が呼ばず、s と矢印はどの行でも呼ばない。s は何も書かずに進み、飛ばした数を数える（ADR-0081 受け入れ条件 6）', async () => {
  const s = await sweepCell({ terms: SWEEP_TERMS, lists: SWEEP_LISTS });
  const before = s.calls.exec.length;
  // A-0004 merge, A-0003 task, A-0005 irreversible.
  for (const want of ['alpha · A-0004 title of A-0004', 'alpha · A-0003 title of A-0003', 'alpha · A-0005 title of A-0005']) {
    while (s.title() !== want && s.title()) await s.key('right');
    assert.equal(s.title(), want);
    for (const k of ['enter', '1', 'enter', '2', 'enter']) await s.key(k);
  }
  assert.equal(s.calls.exec.length, before, `答えられない行のキーで command を呼んだ: ${JSON.stringify(s.calls.exec.slice(before))}`);
  assert.deepEqual(textOf(byId(s.draw(), 'sweep-state')), ['Answer it to the Chief of Staff.']);
  // s and the arrows on every row, from the start to the end and back.
  await s.key('left'); await s.key('left'); await s.key('left'); await s.key('left');
  assert.equal(s.title(), 'alpha · A-0001 title of A-0001');
  for (let n = 0; n < 6; n++) await s.key('s');
  for (let n = 0; n < 8; n++) await s.key('left');
  for (let n = 0; n < 8; n++) await s.key('right');
  assert.equal(s.calls.exec.length, before, 's か矢印で command を呼んだ');
  assert.match(textOf(byId(s.draw(), 'sweep-done'))[0], /^All 6 seen: 0 answered, 6 skipped/);
});

await check('waiting: 捌く画面は開いた時に組ごとに 1 回、答えが通ったあとその組を 1 回だけ読み、時計では読まない（ADR-0081 受け入れ条件 7）', async () => {
  const s = await sweepCell({ terms: SWEEP_TERMS, lists: SWEEP_LISTS });
  assert.equal(s.listCalls().length, 3, '開いた時の読みが組ごとに 1 回でない');
  assert.equal(s.calls.every, 0, '定期の読みを置いた');
  // Every timer the sweep set (the keyboard's, the calls' time limits), run as a clock 60 s on would: no read.
  for (const [, fn] of s.calls.after) fn(s.cx);
  await s.settle();
  await s.key('right'); await s.key('left');
  assert.equal(s.listCalls().length, 3, '時計か移動で読んだ');
  await s.key('enter'); await s.key('enter');
  assert.deepEqual(s.listCalls().slice(3).map((c) => [c[1].at(-1), c[2].on]), [['alpha', null]], '答えたあとに読んだ組が違う');
  for (const [, fn] of s.calls.after) fn(s.cx);
  await s.settle();
  assert.equal(s.listCalls().length, 4, '答えたあとの読みが 1 回でない');
  // No clock outside cx.timer either (setTimeout, setInterval).
  assert.equal(s.calls.timeouts, 0, 'cx.timer の外の時計を使った');
});

// What the pre-review rebuttal found: calls that never answer, unreadable projects, the wait on every arrival,
// keys pressed during an answer, reads coming back out of order, the clipboard, the inbox's order, the hint.
await check('waiting: 捌く画面で andon が返らない組は、時間の上限で読めなかった組として 1 行出し、ほかの組で進む。返らない答えも上限で理由を出して、行がまた答えを受ける', async () => {
  const hung = new Promise(() => {});
  const s = await sweepCell({ terms: [sweepCos('t1', 'alpha'), sweepCos('t9', 'gamma')],
    lists: { alpha: listOf('alpha', [decide('A-0001', 1)]), gamma: () => hung }, answer: () => hung });
  assert.deepEqual(textOf(byId(s.draw(), 'sweep-note')), ['Reading…']);
  const limits = s.calls.after.filter(([ms]) => ms > 1000);
  assert.ok(limits.length >= 2, `読みに時間の上限を置かない: ${s.calls.after.map(([ms]) => ms)}`);
  for (const [, fn] of limits) fn(s.cx);
  await tick(); await s.settle();
  assert.equal(s.title(), 'alpha · A-0001 title of A-0001', '返らない組があると進まない');
  assert.match(textOf(byId(s.draw(), 'sweep-lost-0'))[0], /^Can't read gamma: andon waiting list did not answer in time$/);
  await s.key('enter'); await s.key('enter');
  assert.deepEqual(textOf(byId(s.draw(), 'sweep-state')), ['Answering…']);
  const answerLimit = s.calls.after.slice(-1)[0];
  assert.ok(answerLimit[0] > 1000, '答えに時間の上限を置かない');
  answerLimit[1](s.cx);
  await tick(); await s.settle();
  assert.match(textOf(byId(s.draw(), 'sweep-failed'))[0], /^Not answered in time: /, '返らない答えに理由が出ない');
  await s.key('enter');
  assert.equal(s.answers().length, 2, '返らなかった行がまた答えを受けない');
});

await check('waiting: 捌く画面で読めなかった組があって行が 0 件なら、待ちが無いと言い切らない', async () => {
  const fail = { code: 1, stdout: '', stderr: 'boom' };
  const all = await sweepCell({ terms: [sweepCos('t1', 'alpha')], lists: { alpha: fail } });
  const part = await sweepCell({ terms: [sweepCos('t1', 'alpha'), sweepCos('t9', 'gamma')], lists: { alpha: listOf('alpha', []), gamma: fail } });
  for (const s of [all, part]) {
    const said = textOf(byId(s.draw(), 'sweep-empty'));
    assert.deepEqual(said, ['Nothing is waiting on you in the projects that could be read'], `読めない組があるのに: ${said}`);
  }
  const none = await sweepCell({ terms: [sweepCos('t1', 'alpha')], lists: { alpha: listOf('alpha', []) } });
  assert.deepEqual(textOf(byId(none.draw(), 'sweep-empty')), ['Nothing is waiting on you']);
});

await check('waiting: 捌く画面の 0.7 秒の待ちは、開いた時と矢印・s で移った時にも効く（決定の記録 2026-12-12-sweep-settle-on-every-arrival）', async () => {
  const items = [decide('A-0001', 1), decide('A-0006', 1), decide('A-0007', 1)];
  const s = await sweepCell({ terms: [sweepCos('t1', 'alpha')], lists: { alpha: listOf('alpha', items) }, settleMs: 60 * 60 * 1000 });
  const pickedAny = () => walk(s.draw()).some((n) => /^sweep-option-/.test(String(last(n, 'id') ?? '')) && args(n, 'bg').length > 0);
  await s.key('enter'); await s.key('1');
  assert.ok(!pickedAny(), '開いた直後のキーで選んだ');
  s.ns.SWEEP.settleMs = 0;
  await s.key('enter');
  assert.ok(pickedAny(), '待ったあとに選べない');
  for (const move of ['right', 's']) {
    s.ns.SWEEP.settleMs = 60 * 60 * 1000;
    await s.key(move);
    await s.key('enter'); await s.key('2');
    assert.ok(!pickedAny(), `${move} で移った直後のキーで選んだ`);
    s.ns.SWEEP.settleMs = 0;
  }
  assert.equal(s.answers().length, 0);
});

await check('waiting: 捌く画面で答えの途中に押した Enter は 2 度目を呼ばず、途中で別の行へ移ったら、答えが返っても移った行に留まる', async () => {
  const d = deferred();
  const s = await sweepCell({ terms: [sweepCos('t1', 'alpha')], lists: { alpha: listOf('alpha', [decide('A-0001', 1), decide('A-0006', 1), decide('A-0007', 1)]) }, answer: () => d.promise });
  await s.key('enter'); await s.key('enter'); await s.key('enter'); await s.key('enter');
  assert.equal(s.answers().length, 1, '答えの途中の Enter で 2 度呼んだ');
  await s.key('right');
  assert.equal(s.title(), 'alpha · A-0006 title of A-0006');
  d.resolve(okRun('answered\n'));
  await tick(); await s.settle();
  assert.equal(s.title(), 'alpha · A-0006 title of A-0006', '前の行の答えが返ったら、移った行から飛ばされた');
});

await check('waiting: 捌く画面で同じ組の読み直しが順を違えて返っても、古い読みで新しい読みを上書きしない', async () => {
  const stale = deferred();
  const all = [decide('A-0001', 1), decide('A-0006', 1), decide('A-0007', 1)];
  const s = await sweepCell({ terms: [sweepCos('t1', 'alpha')],
    lists: { alpha: (n) => (n === 1 ? listOf('alpha', all) : n === 2 ? stale.promise : listOf('alpha', [])) } });
  await s.key('enter'); await s.key('enter');
  await s.key('enter'); await s.key('enter');
  assert.equal(s.answers().length, 2);
  assert.equal(s.listCalls().length, 3);
  // The read after the first answer comes back last, still listing A-0007 (answered elsewhere meanwhile).
  stale.resolve(listOf('alpha', all));
  await tick(); await s.settle();
  assert.equal(s.title(), 'alpha · A-0007 title of A-0007');
  assert.match(textOf(byId(s.draw(), 'sweep-state'))[0], /^No longer waiting/, '古い読みが新しい読みを上書きした');
  await s.key('enter'); await s.key('enter');
  assert.equal(s.answers().length, 2, '古い読みで、消えた行に答えた');
});

await check('waiting: 写す口は、葉が返るまでの間にクリップボードが替わったら上書きせず、ペインで場所が移ったら書かない', async () => {
  const d = deferred();
  const s = await sweepCell({ terms: [sweepCos('t1', 'alpha')], lists: { alpha: listOf('alpha', [later({ kind: 'task', id: 'A-0003', title: 'title of A-0003', since: '2026-12-01T10:00:00Z', holds: [] })]) },
    handoff: () => d.promise });
  await s.key('y');
  s.calls.clipNow = 'copied by hand meanwhile';
  d.resolve(okRun('handoff\n'));
  await tick(); await s.settle();
  assert.deepEqual(s.calls.clip, [], '替わったクリップボードを上書きした');
  assert.match(textOf(byId(s.draw(), 'sweep-failed'))[0], /^Not copied: the clipboard changed/);
  // The pane: the place moves while the leaf runs.
  const h = deferred();
  const pane = await waitingPane(json(SAMPLE_WAITING), { handoff: h.promise });
  pane.v.toggle('S-0031');
  clickOn(pane.cx)(byId(pane.draw(), 'waiting-handoff-S-0031'));
  pane.here.cwd = '/srv/cell/projects/other';
  h.resolve(okRun('handoff\n'));
  await tick(); await pane.cx.settle();
  assert.deepEqual(pane.calls.clip, [], '場所が移ったのにクリップボードへ書いた');
});

await check('waiting: 捌く画面の組の並びは inbox と同じく手元を local と呼んで並べ、出力の project が違う組は読めなかった組にし、読み直しに落ちた組の行は理由を出して答えを受けない', async () => {
  const s = await sweepCell({ terms: [sweepCos('t1', 'alpha'), sweepCos('box/t2', 'alpha')],
    lists: { alpha: listOf('alpha', [decide('A-0001', 1)]) } });
  assert.deepEqual(s.listCalls().map((c) => c[2].on), ['box', null], '組の順が inbox（box・local）と違う');
  const other = await sweepCell({ terms: [sweepCos('t1', 'alpha')], lists: { alpha: listOf('beta', [decide('B-0001', 1)]) } });
  assert.deepEqual(textOf(byId(other.draw(), 'sweep-lost-0')), ["Can't read alpha: andon waiting list answered for beta"]);
  assert.equal(other.title(), null, '別のプロジェクトの出力を並べた');
  const again = await sweepCell({ terms: [sweepCos('t1', 'alpha')],
    lists: { alpha: (n) => (n === 1 ? listOf('alpha', [decide('A-0001', 1), decide('A-0006', 1)]) : { code: 1, stdout: '', stderr: 'boom' }) } });
  await again.key('enter'); await again.key('enter');
  assert.match(textOf(byId(again.draw(), 'sweep-state'))[0], /^Can't read alpha again: andon waiting list failed: boom$/);
  await again.key('enter'); await again.key('enter');
  assert.equal(again.answers().length, 1, '読み直しに落ちた組の行に答えた');
});

await check('waiting: 捌く画面の下の行は、推奨の無い判断に Enter の推奨を出さない。同じ課題の別の種類の行は、飛ばした数と写した印を分けて持つ', async () => {
  const noPick = decide('A-0001', 1, { options: [{ label: 'a' }, { label: 'b' }] });
  const s = await sweepCell({ terms: [sweepCos('t1', 'alpha')], lists: { alpha: listOf('alpha', [noPick]) } });
  const hint = textOf(byId(s.draw(), 'sweep-keys'))[0];
  assert.ok(!hint.includes('recommended') && hint.includes('1-9 pick'), `推奨の無い判断の案内: ${hint}`);
  const merge = { kind: 'merge', id: 'A-0010', title: 'title of A-0010', since: '2026-12-10T10:00:00Z', pr: 'https://github.com/example/sample-site/pull/9', holds: [] };
  const task = { kind: 'task', id: 'A-0010', title: 'title of A-0010', since: '2026-12-10T10:00:00Z', holds: [] };
  const t = await sweepCell({ terms: [sweepCos('t1', 'alpha')], lists: { alpha: listOf('alpha', [merge, task]) } });
  await t.key('s'); await t.key('y'); await t.key('right');
  assert.match(textOf(byId(t.draw(), 'sweep-done'))[0], /^All 2 seen: 0 answered, 1 skipped/, '別の種類の行の飛ばした印が重なった');
  await t.key('left'); await t.key('left');
  assert.ok(!byId(t.draw(), 'sweep-copied'), 'マージの行に手作業の写した印が出た');
});

await check('waiting: 手作業の行でペインの写すボタンと捌く画面の y が andon task handoff をその行のプロジェクトとマシンで呼び、出力をそのままクリップボードへ書く。落ちたら理由を 1 行出して書かない。ほかの行にはボタンが無く y が呼ばない（ADR-0081 受け入れ条件 8）', async () => {
  const text = '前置き\n---\nalpha A-0003\n  手順 1\n';
  // The pane.
  const pane = await waitingPane(json(SAMPLE_WAITING), { handoff: okRun(text) });
  for (const id of ['S-0021', 'S-0030-1', 'S-0031']) pane.v.toggle(id);
  let tree = pane.draw();
  assert.ok(!byId(tree, 'waiting-handoff-S-0021') && !byId(tree, 'waiting-handoff-S-0030-1'), 'マージか判断の行に写すボタンがある');
  clickOn(pane.cx)(byId(tree, 'waiting-handoff-S-0031'));
  await pane.cx.settle();
  assert.deepEqual(pane.calls.exec.at(-1), ['andon', ['task', 'handoff', 'S-0031', '--project', 'sample-site'], { cwd: '/srv/cell/projects/sample-site', on: null }]);
  assert.deepEqual(pane.calls.clip, [text], 'クリップボードに出力がそのまま入らない');
  assert.deepEqual(textOf(byId(pane.draw(), 'waiting-handoff-S-0031')), ['Copied'], '写したことを知らせない');
  for (const [reply, want] of [
    [{ code: 2, stdout: '', stderr: 'andon: 知らない sub-command: task' }, /^This cell's andon has no andon task handoff: update the cell's Andon$/],
    [{ code: 1, stdout: '', stderr: 'andon task handoff: S-0031 は手作業でない\nmore' }, /^Not copied: andon task handoff: S-0031 は手作業でない$/],
    [okRun(''), /^Not copied: andon task handoff printed nothing$/],
    [new Error('spawn andon ENOENT'), /^Can't run andon task handoff: spawn andon ENOENT$/],
  ]) {
    const p = await waitingPane(json(SAMPLE_WAITING), { handoff: reply });
    p.v.toggle('S-0031');
    clickOn(p.cx)(byId(p.draw(), 'waiting-handoff-S-0031'));
    await p.cx.settle();
    const said = textOf(byId(p.draw(), 'waiting-handoff-failed-S-0031') ?? { kids: [], calls: [] });
    assert.equal(said.length, 1, `理由が 1 行でない: ${said}`);
    assert.match(said[0], want);
    assert.deepEqual(p.calls.clip, [], '落ちたのにクリップボードへ書いた');
  }
  // The sweep: y on the task row of alpha (local), nothing on the others.
  const s = await sweepCell({ terms: SWEEP_TERMS, lists: SWEEP_LISTS, handoff: () => okRun(text) });
  const handoffs = () => s.calls.exec.filter((c) => c[1][0] === 'task');
  for (let n = 0; n < 6 && s.title(); n++) {
    if (s.title() !== 'alpha · A-0003 title of A-0003') await s.key('y');
    await s.key('right');
  }
  assert.equal(handoffs().length, 0, '手作業でない行で y が呼んだ');
  for (let n = 0; n < 3; n++) await s.key('left');
  assert.equal(s.title(), 'alpha · A-0003 title of A-0003');
  await s.key('y');
  assert.deepEqual(handoffs(), [['andon', ['task', 'handoff', 'A-0003', '--project', 'alpha'], { cwd: null, on: null }]]);
  assert.deepEqual(s.calls.clip, [text]);
  assert.ok(byId(s.draw(), 'sweep-copied'), '写したことを知らせない');
  // On another machine, and a cell without the leaf.
  const b = await sweepCell({ terms: [sweepCos('m2/t5', 'beta')], lists: { beta: listOf('beta', [{ kind: 'task', id: 'B-0009', title: 'title of B-0009', since: '2026-12-01T10:00:00Z', holds: [] }]) },
    handoff: () => ({ code: 2, stdout: '', stderr: 'andon: 知らないコマンド: task handoff' }) });
  await b.key('y');
  assert.deepEqual(b.calls.exec.at(-1), ['andon', ['task', 'handoff', 'B-0009', '--project', 'beta'], { cwd: null, on: 'm2' }]);
  assert.deepEqual(b.calls.clip, [], '落ちたのにクリップボードへ書いた');
  assert.deepEqual(textOf(byId(b.draw(), 'sweep-failed')), ["This cell's andon has no andon task handoff: update the cell's Andon"]);
});

await check('waiting: 捌く画面の c は組の Chief of Staff へ行って閉じ、o は PR かリンクを開き、Esc は閉じる。Chief of Staff も読めるものも無いときは描くだけ', async () => {
  const s = await sweepCell({ terms: SWEEP_TERMS, lists: SWEEP_LISTS });
  await s.key('right');
  await s.key('o');
  assert.deepEqual(s.calls.exec.at(-1), ['xdg-open', ['https://github.com/example/sample-site/pull/8'], { cwd: null, on: null }], 'o で PR を開かない');
  await s.key('right');
  await s.key('c');
  assert.deepEqual(s.calls.run.at(-1), ['agent.focus', { terminal: 'm2/t5' }], 'c で組の Chief of Staff へ行かない');
  assert.deepEqual(s.calls.closed, ['ov-1'], 'c で閉じない');
  await s.key('escape');
  assert.deepEqual(s.calls.closed, ['ov-1', 'ov-1'], 'Esc で閉じない');
  const none = await sweepCell({ terms: [], lists: {} });
  assert.deepEqual(textOf(byId(none.draw(), 'sweep-note')), ['No Chief of Staff is running: nothing to read.']);
  const empty = await sweepCell({ terms: [sweepCos('t1', 'alpha')], lists: { alpha: listOf('alpha', []) } });
  assert.deepEqual(textOf(byId(empty.draw(), 'sweep-empty')), ['Nothing is waiting on you']);
});

await check('waiting: リンクと PR を開くもの（explorer.exe・xdg-open）が起動しないか失敗したら、開けない理由を行に出す（捌く画面の o も）。explorer.exe の終了コード 1 は、stderr が空なら開けたと読む', async () => {
  const items = [...SAMPLE_WAITING.items, TASK_STEPS];
  for (const [name, platform, opener, want] of [
    ['起動しない', 'linux', () => { throw new Error('cannot start xdg-open: program not found'); }, /^Not opened: can't start xdg-open: cannot start xdg-open: program not found$/],
    ['stderr で失敗', 'linux', () => ({ code: 3, stdout: '', stderr: 'xdg-open: no method available for opening the link\n' }), /^Not opened: xdg-open: no method available for opening the link$/],
    ['explorer.exe が起動しない（WSL の interop が無い）', 'windows', () => { throw new Error('cannot start explorer.exe: program not found'); }, /^Not opened: can't start explorer\.exe: /],
    ['explorer.exe が終了コード 1 で stderr を出す', 'windows', () => ({ code: 1, stdout: '', stderr: 'WSL interop failed\n' }), /^Not opened: WSL interop failed$/],
    ['explorer.exe が終了コード 255', 'windows', () => ({ code: 255, stdout: '', stderr: '' }), /^Not opened: explorer\.exe failed \(exit 255\)$/],
  ]) {
    let failing = true;
    const p = await waitingPane(json({ ...SAMPLE_WAITING, items }), { platform, opener: (...a) => (failing ? opener(...a) : platform === 'windows' ? { code: 1, stdout: '', stderr: '' } : { code: 0, stdout: '', stderr: '' }) });
    p.v.toggle('S-0033');
    p.v.toggle('S-0021');
    const links = walk(byId(p.draw(), 'waiting-detail-S-0033')).filter((n) => /^waiting-link-/.test(String(last(n, 'id') ?? '')));
    clickOn(p.cx)(links[0]);
    clickOn(p.cx)(byId(p.draw(), 'waiting-pr-S-0021'));
    await p.cx.settle();
    for (const k of ['S-0033', 'S-0021']) {
      const shown = byId(p.draw(), `waiting-open-failed-${k}`);
      assert.ok(shown, `${name}: ${k} の行に開けない理由を出さない`);
      assert.match(textOf(shown)[0] ?? '', want, `${name}: ${k} の理由が ${textOf(shown)}`);
    }
    // The next try that opens takes the reason away.
    failing = false;
    clickOn(p.cx)(byId(p.draw(), 'waiting-pr-S-0021'));
    await p.cx.settle();
    assert.ok(!byId(p.draw(), 'waiting-open-failed-S-0021'), `${name}: 開けた次の回も理由を残した`);
  }
  // explorer.exe that exits 1 with nothing on stderr opened the link: no reason.
  const ok = await waitingPane(json({ ...SAMPLE_WAITING, items }), { platform: 'windows', opener: () => ({ code: 1, stdout: '', stderr: '' }) });
  ok.v.toggle('S-0021');
  clickOn(ok.cx)(byId(ok.draw(), 'waiting-pr-S-0021'));
  await ok.cx.settle();
  assert.deepEqual(ok.calls.exec.at(-1), ['explorer.exe', ['https://github.com/example/sample-site/pull/41'], { cwd: undefined, on: null }]);
  assert.ok(!byId(ok.draw(), 'waiting-open-failed-S-0021'), 'explorer.exe の終了コード 1（stderr が空）を開けないと読んだ');
  // A slow try that fails after a later try opened: the later one stands, the late reason doesn't show.
  const held = [];
  const slow = await waitingPane(json({ ...SAMPLE_WAITING, items }), { opener: (_c, a) => (a[0] === 'https://github.com/example/sample-site/settings/rules/123'
    ? new Promise((r) => held.push(() => r({ code: 3, stdout: '', stderr: 'xdg-open: too late\n' }))) : { code: 0, stdout: '', stderr: '' }) });
  slow.v.toggle('S-0033');
  const slowLinks = walk(byId(slow.draw(), 'waiting-detail-S-0033')).filter((n) => /^waiting-link-/.test(String(last(n, 'id') ?? '')));
  clickOn(slow.cx)(slowLinks[0]);
  clickOn(slow.cx)(slowLinks[1]);
  await Promise.race([slow.cx.settle(), new Promise((r) => setTimeout(r, 50))]);
  for (const f of held) f();
  await Promise.race([slow.cx.settle(), new Promise((r) => setTimeout(r, 200))]);
  assert.ok(!byId(slow.draw(), 'waiting-open-failed-S-0033'), '遅れて返った前のリンクの失敗が、あとで開けたリンクのあとに出た');
  // The sweep's o: why it didn't open shows with the row.
  const sw = await sweepCell({ terms: SWEEP_TERMS, lists: SWEEP_LISTS, opener: () => ({ code: 4, stdout: '', stderr: 'xdg-open: no browser\n' }) });
  await sw.key('right');
  await sw.key('o');
  assert.deepEqual(textOf(byId(sw.draw(), 'sweep-failed')), ['Not opened: xdg-open: no browser'], '捌く画面の o で開けない理由を出さない');
  // openWeb is named twice: where it is made, and in openLink. Any other call skips the reason.
  const src = await readFile(`${HOST}/waiting/main.js`, 'utf8');
  assert.equal(src.match(/\bopenWeb\b/g)?.length, 2, 'openLink を通らずに openWeb を使う所がある');
});

await check('waiting: README が捌く画面・キー・写すボタン・keys.json の断片を書き、断片のキーは kanban-board と inbox のキーに当たらない（ADR-0081 受け入れ条件 11）', async () => {
  const readme = await readFile(`${HOST}/waiting/README.md`, 'utf8');
  assert.match(readme, /^## One by one$/m, 'README に捌く画面の節が無い');
  for (const k of ['`Enter`', '`1`–`9`', '`s`', '`←`', '`c`', '`o`', '`y`', '`Esc`']) assert.ok(readme.includes(k), `README にキー ${k} が無い`);
  assert.match(readme, /\*\*Copy for Claude Code\*\*/, 'README に写すボタンが無い');
  const block = readme.match(/^## Add a key\n[\s\S]*?```json\n([\s\S]*?)```/m);
  assert.ok(block, 'README に keys.json の断片が無い');
  const snippet = JSON.parse(block[1]);
  const bound = Object.entries(snippet.global ?? {});
  assert.deepEqual(bound.map(([, a]) => a), ['mod.open:waiting'], '断片が捌く画面を開く 1 行でない');
  const taken = [...Object.keys(JSON.parse(await readFile(`${HOST}/kanban-board/keys.json`, 'utf8')).global), ...Object.keys(JSON.parse(await readFile(`${HOST}/inbox/keys.json`, 'utf8')).global)];
  assert.ok(taken.includes('ctrl-shift-y') && taken.includes('ctrl-shift-j'), 'ほかの mod のキーを読めていない');
  assert.ok(!taken.includes(bound[0][0]), `断片のキー ${bound[0][0]} がほかの mod のキーに当たる`);
  // The App doesn't read a mod's keys.json: the mod ships none.
  assert.ok(!(await files(`${HOST}/waiting`)).some((f) => f.endsWith('keys.json')), 'waiting に keys.json を置いた（App は読まない）');
});

await check('waiting: 反論の段で直した疑いの変種（返らない葉・名前の形で読めない組だけ・遅れて返る失敗・ペインのクリップボード・ほかのマシンの名前・読み直しの別のプロジェクト・users の案内・問いの形でない判断の key）', async () => {
  const hung = new Promise(() => {});
  const taskA3 = later({ kind: 'task', id: 'A-0003', title: 'title of A-0003', since: '2026-12-01T10:00:00Z', holds: [] });
  // The leaf never answers: the limit gives a reason, and nothing is written.
  const s = await sweepCell({ terms: [sweepCos('t1', 'alpha')], lists: { alpha: listOf('alpha', [taskA3]) }, handoff: () => hung });
  await s.key('y');
  s.calls.after.at(-1)[1](s.cx);
  await tick(); await s.settle();
  assert.deepEqual(textOf(byId(s.draw(), 'sweep-failed')), ['Not copied: andon task handoff did not answer in time']);
  assert.deepEqual(s.calls.clip, []);
  // Every project unreadable by its name alone.
  const bad = await sweepCell({ terms: [sweepCos('t7', 'Bad Name')], lists: {} });
  assert.deepEqual(textOf(byId(bad.draw(), 'sweep-empty')), ['Nothing is waiting on you in the projects that could be read']);
  // A stale read that failed doesn't overwrite a newer good one.
  const stale = deferred();
  const all = [decide('A-0001', 1), decide('A-0006', 1), decide('A-0007', 1)];
  const r = await sweepCell({ terms: [sweepCos('t1', 'alpha')],
    lists: { alpha: (n) => (n === 1 ? listOf('alpha', all) : n === 2 ? stale.promise : listOf('alpha', [all[2]])) } });
  await r.key('enter'); await r.key('enter'); await r.key('enter'); await r.key('enter');
  stale.resolve({ code: 1, stdout: '', stderr: 'old failure' });
  await tick(); await r.settle();
  await r.key('enter'); await r.key('enter');
  assert.equal(r.answers().length, 3, '遅れて返った失敗で、新しい読みにある行が答えを受けない');
  // The pane: the clipboard changed while the leaf ran.
  const h = deferred();
  const pane = await waitingPane(json(SAMPLE_WAITING), { handoff: h.promise });
  let held = 'before';
  pane.cx.read_from_clipboard = () => held;
  pane.v.toggle('S-0031');
  clickOn(pane.cx)(byId(pane.draw(), 'waiting-handoff-S-0031'));
  held = 'copied by hand';
  h.resolve(okRun('handoff\n'));
  await tick(); await pane.cx.settle();
  assert.deepEqual(pane.calls.clip, [], 'ペインで替わったクリップボードを上書きした');
  assert.match(textOf(byId(pane.draw(), 'waiting-handoff-failed-S-0031'))[0], /^Not copied: the clipboard changed/);
  // Machine names on both sides of "local".
  const m = await sweepCell({ terms: [sweepCos('zeta/t3', 'alpha'), sweepCos('t1', 'alpha'), sweepCos('a/t2', 'alpha')], lists: { alpha: listOf('alpha', []) } });
  assert.deepEqual(m.listCalls().map((c) => c[2].on), ['a', null, 'zeta'], '組の順が inbox と違う');
  // A read again that answers for another project.
  const o = await sweepCell({ terms: [sweepCos('t1', 'alpha')],
    lists: { alpha: (n) => listOf(n === 1 ? 'alpha' : 'beta', [decide('A-0001', 1), decide('A-0006', 1)]) } });
  await o.key('enter'); await o.key('enter');
  assert.match(textOf(byId(o.draw(), 'sweep-state'))[0], /^Can't read alpha again: andon waiting list answered for beta$/);
  await o.key('enter'); await o.key('enter');
  assert.equal(o.answers().length, 1, '別のプロジェクトの読み直しで答えた');
  // A users question with a pick: no recommended Enter in the hint.
  const u = await sweepCell({ terms: [sweepCos('t1', 'alpha')], lists: { alpha: listOf('alpha', [decide('A-0001', 1, { kind: 'users' })]) } });
  assert.ok(!textOf(byId(u.draw(), 'sweep-keys'))[0].includes('recommended'), 'users の問いに推奨の Enter を案内した');
  // A decision without a question number and a task of the same issue.
  const noQ = { kind: 'decision', id: 'A-0011', title: 'title of A-0011', since: '2026-12-10T10:00:00Z', reason: 'ask the owner', holds: [] };
  const t = await sweepCell({ terms: [sweepCos('t1', 'alpha')], lists: { alpha: listOf('alpha', [noQ, { ...noQ, kind: 'task' }]) } });
  await t.key('s'); await t.key('right');
  assert.match(textOf(byId(t.draw(), 'sweep-done'))[0], /^All 2 seen: 0 answered, 1 skipped/, '問いの形でない判断と手作業の飛ばした印が重なった');
});

// Flow (ADR-0042 decision 13, acceptance 11): sample ledgers as the board reads them.
const ledgerOf = (slug, extra = {}) => ({ root: `/cell/projects/${slug}`, slug, name: slug, columns: ['todo', 'queued', 'doing', 'review', 'done'], repos: [], phases: [], ...extra });
const issueOf = (slug, id, fields) => ({ id, slug, root: `/cell/projects/${slug}`, key: `${slug}/${id}`, title: id, ...fields });
// Ten issues: a parent with five under it, a review waiting on the owner, what waits behind it, and
// done issues with nothing open near them.
const TEN = [
  issueOf('sample-site', 'S-0001', { status: 'todo' }),
  issueOf('sample-site', 'S-0002', { status: 'done', parent: 'S-0001' }),
  issueOf('sample-site', 'S-0003', { status: 'doing', parent: 'S-0001', after: ['S-0002'] }),
  issueOf('sample-site', 'S-0004', { status: 'todo', parent: 'S-0001', after: ['S-0003'] }),
  issueOf('sample-site', 'S-0005', { status: 'queued', parent: 'S-0001', after: ['S-0004', 'S-0003'] }),
  issueOf('sample-site', 'S-0006', { status: 'todo', parent: 'S-0001', after: ['S-0005', 'S-0002'] }),
  issueOf('sample-site', 'S-0007', { status: 'done' }),
  issueOf('sample-site', 'S-0008', { status: 'review' }),
  issueOf('sample-site', 'S-0009', { status: 'todo', after: ['S-0008'], not_before: '2026-12-01' }),
  issueOf('sample-site', 'S-0010', { status: 'done', parent: 'S-0007' }),
];
const flowShape = (rows) => fromMod(rows).map((r) => r.kind === 'task' ? `${'  '.repeat(r.depth)}${r.task.id}@${r.stage}${r.faded ? ' faded' : ''}${r.wait ? ` ${r.wait}` : ''}` : `${'  '.repeat(r.depth)}[${r.kind}] ${r.label}`);

// 課題の連なりを mod に出し（ADR-0042 決めたこと 2）、ボードに Flow を足す（ADR-0042 決めたこと 13）
await check('kanban-board: Flow は親の課題・課題の木を作り、待つ相手のいない課題を 1 段目に、前の課題を 2 つ待つ課題を後ろのほうの相手の 1 つ右に置く。済んだ相手は数えない（ADR-0042 受け入れ条件 11。課題 10 件の見本）', async () => {
  const { flowRows } = await load(`${HOST}/kanban-board`, { window: () => ({ platform: 'linux' }) });
  const waits = new Map([['sample-site/S-0008', 'merge']]);
  const rows = flowRows([ledgerOf('sample-site')], TEN, waits, { all: false });
  assert.deepEqual(flowShape(rows), [
    'S-0008@1 merge',        // holds an owner wait: first
    'S-0001@1',              // holds work in progress (S-0003)
    '  S-0003@1',            // waits only on S-0002, which is done
    '  S-0002@1 faded',      // done, shown faded while its parent has open issues
    '  S-0004@2',
    '  S-0005@3',            // waits on S-0004 (stage 2) and S-0003 (stage 1): one right of S-0004
    '  S-0006@4',
    'S-0009@2',              // behind S-0008
  ], 'Flow の木と段が違う（S-0007・S-0010 は済んで近くに開いた課題が無いので出ない）');
  assert.ok(!rows.some((r) => r.kind === 'milestone'), 'phases の無いプロジェクトにマイルストンの段が出た');
  // Folding a parent hides what is under it.
  const folded = flowRows([ledgerOf('sample-site')], TEN, waits, { folded: new Set(['task:sample-site/S-0001']) });
  assert.deepEqual(flowShape(folded), ['S-0008@1 merge', 'S-0001@1', 'S-0009@2']);
  // A filter that hides what an issue waits on doesn't move it to stage 1.
  const only = flowRows([ledgerOf('sample-site'), ledgerOf('x')], TEN, waits, { visible: (x) => ['S-0005', 'S-0009'].includes(x.id) });
  assert.deepEqual(flowShape(only), ['S-0009@2', 'S-0005@3'], '絞り込みで隠れた待つ相手を段に数えていない');
  // Every issue in a cycle is stage 1; what waits on the cycle sits one right of it.
  const cycle = [
    issueOf('sample-site', 'S-0001', { status: 'todo', after: ['S-0002'] }),
    issueOf('sample-site', 'S-0002', { status: 'todo', after: ['S-0001'] }),
    issueOf('sample-site', 'S-0003', { status: 'todo', after: ['S-0005'] }),
    issueOf('sample-site', 'S-0004', { status: 'todo', after: ['S-0003'] }),
    issueOf('sample-site', 'S-0005', { status: 'todo', after: ['S-0004'] }),
    issueOf('sample-site', 'S-0006', { status: 'todo', after: ['S-0002', 'S-0004'] }),
  ];
  assert.deepEqual(flowShape(flowRows([ledgerOf('sample-site')], cycle, new Map())).sort(),
    ['S-0001@1', 'S-0002@1', 'S-0003@1', 'S-0004@1', 'S-0005@1', 'S-0006@2'], '循環の課題が段 1 でない');
});

await check('kanban-board: Flow は全部のプロジェクトでプロジェクトの段を、phases のあるプロジェクトだけマイルストンの段を phases の順に出し、phase の無い課題を No milestone にまとめる（ADR-0042 受け入れ条件 11。phases のある見本）', async () => {
  const { flowRows } = await load(`${HOST}/kanban-board`, { window: () => ({ platform: 'linux' }) });
  const road = ledgerOf('road', { name: 'Road map', phases: [{ id: 'm1', title: 'Beta' }, { id: 'm2', title: 'Launch' }] });
  const tasks = [
    issueOf('road', 'R-0001', { status: 'todo', phase: 'm2' }),
    issueOf('road', 'R-0002', { status: 'doing', phase: 'm1' }),
    issueOf('road', 'R-0003', { status: 'todo', phase: 'm1', after: ['R-0002'] }),
    issueOf('road', 'R-0004', { status: 'todo' }),
    issueOf('sample-site', 'S-0001', { status: 'todo' }),
  ];
  const rows = flowRows([ledgerOf('sample-site'), road], tasks, new Map(), { all: true });
  assert.deepEqual(flowShape(rows), [
    '[project] Road map',    // holds work in progress: above sample-site
    '  [milestone] Beta',
    '    R-0002@1',
    '    R-0003@2',
    '  [milestone] Launch',
    '    R-0001@1',
    '  [milestone] No milestone',
    '    R-0004@1',
    '[project] sample-site',
    '  S-0001@1',
  ]);
  const one = flowRows([road], tasks.filter((x) => x.slug === 'road'), new Map(), { all: false });
  assert.ok(!one.some((r) => r.kind === 'project'), 'ひとつのプロジェクトの表示にプロジェクトの段が出た');
});

await check('kanban-board: Flow は課題を自分の phase の段に、phase が無ければいちばん近い親の phase の段に出し、親の見出しを子の出る段ごとに子の上に出す（ADR-0075 決めたこと 15・受け入れ条件 8）', async () => {
  const { flowRows } = await load(`${HOST}/kanban-board`, { window: () => ({ platform: 'linux' }) });
  const road = ledgerOf('road', { name: 'Road map', phases: [{ id: 'a', title: 'Aim A' }, { id: 'b', title: 'Aim B' }] });
  const tasks = [
    issueOf('road', 'R-0001', { status: 'todo', phase: 'a' }),
    issueOf('road', 'R-0002', { status: 'doing', parent: 'R-0001', phase: 'b' }),
    issueOf('road', 'R-0003', { status: 'todo', parent: 'R-0001' }),
    issueOf('road', 'R-0004', { status: 'todo', parent: 'R-0003' }),            // two parents up: a
    issueOf('road', 'R-0005', { status: 'todo', parent: 'R-0003', phase: 'b' }), // deep in the chain: b
    issueOf('road', 'R-0006', { status: 'todo' }),
    issueOf('road', 'R-0007', { status: 'todo', parent: 'R-0006' }),
    issueOf('road', 'R-0008', { status: 'todo', parent: 'R-0006', phase: 'a' }),
  ];
  const rows = flowRows([road], tasks, new Map());
  assert.deepEqual(flowShape(rows), [
    '[milestone] Aim A',
    '  R-0001@1',
    '    R-0003@1',
    '      R-0004@1',
    '  R-0006@1',            // the heading of R-0008, whose own phase is a
    '    R-0008@1',
    '[milestone] Aim B',
    '  R-0001@1',            // the heading of R-0002 and of R-0005's chain
    '    R-0002@1',
    '    R-0003@1',
    '      R-0005@1',
    '[milestone] No milestone',
    '  R-0006@1',
    '    R-0007@1',
  ], '課題が自分の phase の段に出ていない');
  // A parent repeated as a heading has a key of its own, so rows and their element ids don't clash,
  // and folding it folds only that milestone's heading.
  const keys = fromMod(rows).map((r) => r.key);
  assert.equal(new Set(keys).size, keys.length, `行の key が重なった: ${keys}`);
  assert.ok(keys.includes('task:road/R-0001') && keys.includes('task:road/R-0001@b'), `親の見出しの key が違う: ${keys}`);
  const folded = flowRows([road], tasks, new Map(), { folded: new Set(['task:road/R-0001@b']) });
  assert.deepEqual(flowShape(folded).slice(0, 8), ['[milestone] Aim A', '  R-0001@1', '    R-0003@1', '      R-0004@1', '  R-0006@1', '    R-0008@1', '[milestone] Aim B', '  R-0001@1'],
    'Aim B の見出しを畳むと Aim A の親まで畳まれた');
  assert.ok(!flowShape(folded).includes('    R-0002@1'), 'Aim B の見出しを畳んでも子が出た');
  // A filter that hides the parent doesn't move a child to another milestone.
  const only = flowRows([road], tasks, new Map(), { visible: (x) => x.id === 'R-0004' });
  assert.deepEqual(flowShape(only), ['[milestone] Aim A', '  R-0004@1'], '絞り込みで隠れた親の phase を見ていない');
  // A project without phases shows the same tree as before, whatever the issues' phase.
  assert.deepEqual(flowShape(flowRows([ledgerOf('road')], tasks, new Map())), [
    'R-0001@1', '  R-0002@1', '  R-0003@1', '    R-0004@1', '    R-0005@1', 'R-0006@1', '  R-0007@1', '  R-0008@1',
  ], 'phases の無いプロジェクトの木が変わった');
  // Within a milestone, the order counts only what shows there: an owner wait under another
  // milestone doesn't put a parent first.
  const ranked = [
    issueOf('road', 'R-0001', { status: 'todo', phase: 'b' }),
    issueOf('road', 'R-0002', { status: 'todo', parent: 'R-0001', phase: 'a' }),
    issueOf('road', 'R-0003', { status: 'todo', phase: 'b' }),
    issueOf('road', 'R-0004', { status: 'doing', parent: 'R-0003' }),
  ];
  assert.deepEqual(flowShape(flowRows([road], ranked, new Map([['road/R-0002', 'merge']]))), [
    '[milestone] Aim A', '  R-0001@1', '    R-0002@1 merge',
    '[milestone] Aim B', '  R-0003@1', '    R-0004@1', '  R-0001@1',
  ], 'ほかの段の子の印で段の中の並びが決まった');
  // A done parent shows under its own milestone only while an issue there is open: a milestone
  // whose issues are all done doesn't stay.
  const doneRoot = [
    issueOf('road', 'R-0001', { status: 'done', phase: 'a' }),
    issueOf('road', 'R-0002', { status: 'todo', parent: 'R-0001', phase: 'b' }),
    issueOf('road', 'R-0003', { status: 'done', parent: 'R-0001' }),
  ];
  assert.deepEqual(flowShape(flowRows([road], doneRoot, new Map())), [
    '[milestone] Aim B', '  R-0001@1 faded', '    R-0002@1',
  ], '済んだ課題だけの段が出た');
  // Variants: work in progress under another milestone doesn't put a parent first either; a done
  // chain two deep doesn't keep its milestone; an open issue of the milestone below an issue of
  // another one does keep it.
  const working = [
    issueOf('road', 'R-0001', { status: 'todo', phase: 'b' }),
    issueOf('road', 'R-0002', { status: 'doing', parent: 'R-0001', phase: 'a' }),
    issueOf('road', 'R-0003', { status: 'todo', phase: 'b', after: ['R-0001'] }),
    issueOf('road', 'R-0004', { status: 'todo', phase: 'b' }),
    issueOf('road', 'R-0005', { status: 'doing', parent: 'R-0004' }),
  ];
  assert.deepEqual(flowShape(flowRows([road], working, new Map())).slice(3), ['[milestone] Aim B', '  R-0004@1', '    R-0005@1', '  R-0001@1', '  R-0003@2'],
    'ほかの段の作業中の子で段の中の並びが決まった');
  const doneChain = [
    issueOf('road', 'R-0001', { status: 'done', phase: 'a' }),
    issueOf('road', 'R-0002', { status: 'done', parent: 'R-0001' }),
    issueOf('road', 'R-0003', { status: 'todo', parent: 'R-0002', phase: 'b' }),
  ];
  assert.deepEqual(flowShape(flowRows([road], doneChain, new Map())), ['[milestone] Aim B', '  R-0001@1 faded', '    R-0002@1 faded', '      R-0003@1'],
    '済んだ鎖だけの段が出た');
  const between = [
    issueOf('road', 'R-0001', { status: 'done', phase: 'a' }),
    issueOf('road', 'R-0002', { status: 'todo', parent: 'R-0001', phase: 'b' }),
    issueOf('road', 'R-0003', { status: 'todo', parent: 'R-0002', phase: 'a' }),
  ];
  assert.deepEqual(flowShape(flowRows([road], between, new Map())),
    ['[milestone] Aim A', '  R-0001@1 faded', '    R-0002@1', '      R-0003@1', '[milestone] Aim B', '  R-0001@1 faded', '    R-0002@1'],
    'ほかの段の課題の下にある開いた課題の段が出ない');
  // A loop of parents doesn't hang the walk.
  const loop = [issueOf('road', 'R-0001', { status: 'todo', parent: 'R-0002' }), issueOf('road', 'R-0002', { status: 'todo', parent: 'R-0001' })];
  assert.deepEqual(flowShape(flowRows([road], loop, new Map())), [], '親の輪で行が出た');
});

await check('kanban-board: Flow の印は andon waiting list --json（version 1）をプロジェクトのフォルダで呼んで描く。command が無い・違う version のときは印を出さず、ボードは今までどおり読む（ADR-0042 決めたこと 14）', async () => {
  const tmp = await mkdtemp(path.join(os.tmpdir(), 'kanban-flow-'));
  try {
    const root = `${tmp}/projects/sample-site`;
    await mkdir(`${root}/kanban/issues/S-0008`, { recursive: true });
    await mkdir(`${root}/kanban/issues/S-0009`, { recursive: true });
    await writeFile(`${root}/kanban/config.yaml`, 'version: 3\n');
    await writeFile(`${root}/kanban/issues/S-0008/issue.yaml`, 'title: Review\nstatus: review\n');
    await writeFile(`${root}/kanban/issues/S-0009/issue.yaml`, 'title: Next\nstatus: todo\nafter: [S-0008]\n');
    let answer = null;
    const calls = [];
    const ns = await load(`${HOST}/kanban-board`, {
      window: () => ({ platform: 'linux' }), focused: () => null, panes: () => [], spaces: () => [{ active: true, folder: root }],
      agents: () => [], terminals: () => [], props: () => ({}), watchFolder: async () => { throw new Error('no watching here'); },
      readTextFile: async () => { throw new Error('read without the fixed script'); },
      exec: async (cmd, a, opts = {}) => {
        // The marks are what this looks at: the issues come from the fixed scripts (a cell without `issue board`).
        if (cmd === 'andon' && a[0] === 'issue') return { code: 2, stdout: '', stderr: 'andon: unknown command "issue board"' };
        if (cmd === 'andon') { calls.push([cmd, fromMod(a), opts.cwd]); return answer; }
        if (cmd === 'git') return { code: 128, stdout: '', stderr: 'not a git repository' };
        const r = spawnSync(cmd, a, { cwd: opts.cwd, encoding: 'utf8' });
        return { code: r.status, stdout: r.stdout, stderr: r.stderr };
      },
    });
    const read = async (out) => {
      answer = out;
      const b = new ns.default();
      b.reset();
      // Everything the board spawns (the read, then the marks), run to its end.
      const spawned = [];
      const cx = { notify: () => {}, spawn: (fn) => { spawned.push(fn(cx)); } };
      b.refresh(cx);
      for (let i = 0; i < spawned.length; i++) await spawned[i];
      return b;
    };
    const items = (version) => JSON.stringify({ version, at: '2026-11-21T10:00:00Z', project: 'sample-site', slots: {}, items: [{ kind: 'merge', id: 'S-0008', title: 'Review', since: '2026-11-21T04:43:35Z', holds: ['S-0009'] }] });
    let b = await read({ code: 0, stdout: items(1), stderr: '' });
    assert.equal(b.failure, null, `ボードが読めない: ${JSON.stringify(b.failure)}`);
    assert.deepEqual(calls.at(-1), ['andon', ['waiting', 'list', '--json'], root], 'andon waiting list --json をプロジェクトのフォルダで呼んでいない');
    assert.deepEqual(fromMod(b.waits), new Map([['sample-site/S-0008', 'merge']]));
    const marks = (board) => fromMod(ns.flowRows(board.data.ledgers, board.data.tasks, board.waits).filter((r) => r.wait).map((r) => r.task.id));
    assert.deepEqual(marks(b), ['S-0008']);
    for (const [why, out] of [['version 2', { code: 0, stdout: items(2), stderr: '' }], ['command が無い', { code: 127, stdout: '', stderr: 'andon: not found' }], ['読めない出力', { code: 0, stdout: 'not json', stderr: '' }]]) {
      b = await read(out);
      assert.equal(b.failure, null, `${why}: ボードが読めないことになった`);
      assert.equal(b.data.tasks.length, 2, `${why}: 課題を読んでいない`);
      assert.deepEqual(marks(b), [], `${why}: 印を出した`);
    }
    // A command that never answers stops only the marks: the ledger is read and read again.
    answer = new Promise(() => {});
    const hung = new ns.default();
    hung.reset();
    const spawned = [];
    const cx = { notify: () => {}, spawn: (fn) => { spawned.push(fn(cx)); } };
    hung.refresh(cx);
    await Promise.race([spawned[0], new Promise((r) => setTimeout(r, 3000))]);
    assert.equal(hung.reading, false, '返らない andon waiting list でボードの読みが止まった');
    assert.equal(hung.data?.tasks.length, 2, '返らない andon waiting list で課題を読んでいない');
    hung.refresh(cx);
    await spawned.at(-1);
    assert.ok(hung.checkedAt, '読み直していない');
  } finally {
    await rm(tmp, { recursive: true, force: true });
  }
});

await check('kanban-board: Flow はボタンで開き、棒に状態の名前、オーナー待ちに印、日付を待つ課題に日付を書く', async () => {
  const ui = recordingUi();
  const ns = await load(`${HOST}/kanban-board`, { window: () => ({ platform: 'linux' }), theme: () => ({ ...THEME, done: '#22aa55' }),
    focused: () => null, panes: () => [], spaces: () => [], agents: () => [], terminals: () => [], props: () => ({}) }, ui);
  const b = new ns.default();
  b.init({}, { focus_handle: () => ({ focus() {}, is_focused: () => false }), timer: { every() {}, after() {} }, spawn: () => {} });
  b.where = { key: JSON.stringify([null, null]), cwd: null, on: null };
  const ledger = ledgerOf('sample-site');
  b.root = ledger.root; b.searched = true;
  b.data = { ledgers: [ledger], tasks: TEN, columns: ledger.columns, unreadable: [] };
  b.waits = new Map([['sample-site/S-0008', 'merge']]);
  assert.ok(byId(b.render({}), 'wb-view-flow'), 'Flow のボタンが無い');
  b.view = 'flow';
  // render() re-reads when the place changes; the fake has no folder, so read the Flow body itself.
  const tree = b.flowView({ ...THEME, done: '#22aa55' });
  const text = (n) => walk(n).flatMap((x) => args(x, 'child').map((a) => a[0])).filter((c) => typeof c === 'string');
  assert.ok(text(byId(tree, 'wb-bar-sample-site/S-0003')).includes('Doing'), 'S-0003 の棒に状態の名前が無い');
  assert.deepEqual(text(byId(tree, 'wb-wait-sample-site/S-0008')), ['Merge'], 'オーナー待ちの印が無い');
  assert.ok(text(byId(tree, 'wb-flow-task:sample-site/S-0009')).includes('from 2026-12-01'), '日付を待つ課題に日付が無い');
  assert.ok(!byId(tree, 'wb-flow-task:sample-site/S-0007'), '済んで近くに開いた課題が無い S-0007 が出た');
  // Filtered to S-0005 alone, its bar still sits in stage 3 (two stages of 128px to its left).
  b.filter = 'S-0005';
  const filtered = b.flowView({ ...THEME, done: '#22aa55' });
  const widths = walk(byId(filtered, 'wb-flow-task:sample-site/S-0005')).flatMap((n) => args(n, 'w').map((a) => a[0]));
  assert.ok(widths.includes(256), `絞り込んだ S-0005 の棒が段 3 にない: ${widths}`);
  assert.ok(!byId(filtered, 'wb-flow-task:sample-site/S-0004'), '絞り込みで隠した S-0004 が出た');
});

// Old done issues (ADR-0059 決めたこと 2〜5, acceptance 7–9): the board on a fake clock, with the body drawn.
const NOW = Date.parse('2026-11-24T12:00:00Z');
const hoursAgo = (h) => new Date(NOW - h * 3600 * 1000).toISOString().replace(/\.000Z$/, 'Z');
const textIn = (n) => (n ? walk(n).flatMap((x) => args(x, 'child').map((a) => a[0])).filter((c) => typeof c === 'string') : []);
const idsUnder = (n, prefix) => walk(n).map((x) => last(x, 'id')).filter((x) => typeof x === 'string' && x.startsWith(prefix));
// A board whose focused folder is `root`. `show(data)` puts read contents in place without a read.
async function boardAt(root, herdr = {}, clock = { t: NOW }) {
  const ui = recordingUi();
  const FakeDate = class extends Date { static now() { return clock.t; } };
  const ns = await load(`${HOST}/kanban-board`, { window: () => ({ platform: 'linux' }), theme: () => THEME, focused: () => null, panes: () => [],
    spaces: () => [{ active: true, folder: root }], agents: () => [], terminals: () => [], props: () => ({}),
    exec: async () => ({ code: 1, stdout: '', stderr: 'no machine here' }), ...herdr }, ui, { Date: FakeDate });
  const spawned = [];
  // `after` runs on the real clock: the mod gives up on a call to andon that isn't back in 2 s (ADR-0059 decision 11).
  const cx = { focus_handle: () => ({ focus() {}, is_focused: () => false }), timer: { every() {}, after: (ms, fn) => { setTimeout(fn, ms); } }, notify() {}, stop_propagation() {},
    spawn: (fn) => { spawned.push(fn(cx)); } };
  const b = new ns.default();
  b.init({}, cx);
  return {
    b, cx, clock,
    settle: async () => { for (let i = 0; i < spawned.length; i++) await spawned[i]; },
    show: (ledger, tasks) => {
      b.where = { key: JSON.stringify([root, null]), cwd: root, on: null };
      b.root = root; b.searched = true;
      b.data = { ledgers: [ledger], tasks, columns: ledger.columns, unreadable: [] };
    },
    press: (key, ch = key.length === 1 ? key : '') => b.key({ key, key_char: ch, modifiers: {} }, cx),
    draw: () => b.render(cx),
    click: (node) => { assert.ok(node, '押す所が無い'); args(node, 'on_click').at(-1)[0]({}, cx); },
  };
}

await check('kanban-board: 詳細のリンクと依頼書の Markdown のリンクを開くもの（explorer.exe・xdg-open）が起動しないか失敗したら、開けない理由を詳細に出す。explorer.exe の終了コード 1 は、stderr が空なら開けたと読む', async () => {
  const ledger = ledgerOf('sample-site');
  const tasks = [issueOf('sample-site', 'S-0001', { status: 'todo', links: ['https://example.com/a'] }), issueOf('sample-site', 'S-0002', { status: 'todo' })];
  for (const [name, platform, opener, want] of [
    ['起動しない', 'linux', () => { throw new Error('cannot start xdg-open: program not found'); }, /^Cannot start xdg-open: cannot start xdg-open: program not found$/],
    ['stderr で失敗', 'linux', () => ({ code: 3, stdout: '', stderr: 'xdg-open: no method available\n' }), /^xdg-open: no method available$/],
    ['explorer.exe が起動しない', 'windows', () => { throw new Error('cannot start explorer.exe: program not found'); }, /^Cannot start explorer\.exe: /],
    ['explorer.exe が終了コード 255', 'windows', () => ({ code: 255, stdout: '', stderr: '' }), /^explorer\.exe failed \(exit 255\)$/],
  ]) {
    let failing = true;
    const calls = [];
    const exec = async (cmd, a) => {
      if (!['explorer.exe', 'xdg-open', 'open'].includes(cmd)) return { code: 1, stdout: '', stderr: 'no machine here' };
      calls.push([cmd, fromMod(a)]);
      return failing ? opener() : { code: platform === 'windows' ? 1 : 0, stdout: '', stderr: '' };
    };
    const { b, cx, show, draw, click, settle } = await boardAt(ledger.root, { exec, window: () => ({ platform }) });
    show(ledger, tasks);
    b.openKey = 'sample-site/S-0001'; b.detail = {};
    click(byId(draw(), 'wb-link-0'));
    await settle();
    assert.deepEqual(calls.at(-1), [platform === 'windows' ? 'explorer.exe' : 'xdg-open', ['https://example.com/a']], `${name}: リンクを開くものを呼ばない`);
    assert.match(textIn(byId(draw(), 'wb-link-error'))[0] ?? '', want, `${name}: リンクの開けない理由が ${textIn(byId(draw(), 'wb-link-error'))}`);
    // Another issue opened (each opening makes its detail anew): the reason was for the first one.
    b.openKey = 'sample-site/S-0002'; b.detail = {};
    assert.ok(!byId(draw(), 'wb-link-error'), `${name}: 別の課題の詳細に前の課題の理由を出した`);
    b.openKey = 'sample-site/S-0001'; b.detail = {};
    assert.ok(!byId(draw(), 'wb-link-error'), `${name}: 別の課題を開いて戻ったら、前の理由がまた出た`);
    // A variant: closed and opened again without a draw between.
    click(byId(draw(), 'wb-link-0'));
    await settle();
    assert.ok(byId(draw(), 'wb-link-error'), `${name}: 開き直した課題で理由を出さない`);
    b.openKey = null; b.detail = null;
    b.openKey = 'sample-site/S-0001'; b.detail = {};
    assert.ok(!byId(draw(), 'wb-link-error'), `${name}: 閉じて開き直したら、前の理由がまた出た`);
    // The brief's Markdown link (its on_link_click calls openLink: the fake UI draws no Markdown) fails the
    // same way, and the next try that opens takes the reason away.
    b.openLink('https://example.com/b', cx);
    await settle();
    assert.match(textIn(byId(draw(), 'wb-link-error'))[0] ?? '', want, `${name}: Markdown のリンクの開けない理由を出さない`);
    failing = false;
    click(byId(draw(), 'wb-link-0'));
    await settle();
    assert.ok(!byId(draw(), 'wb-link-error'), `${name}: 開けた次の回も理由を残した`);
  }
  const src = await readFile(`${HOST}/kanban-board/main.js`, 'utf8');
  assert.ok(src.includes('.on_link_click((url, cx) => this.openLink(url, cx))'), '依頼書と報告の Markdown のリンクが openLink を通らない');
  // openWeb is named twice: where it is made, and in openLink. Any other call (in any form) skips the reason.
  assert.equal(src.match(/\bopenWeb\b/g)?.length, 2, 'openLink を通らずに openWeb を使う所がある');
  assert.equal(`${src}\n(x) => { void openWeb(l); }`.match(/\bopenWeb\b/g)?.length, 3, '数える式が何も見ていない');
});

await check('kanban-board: 戻った道で、Board の Done の列は 24 時間のうちに片付いた課題だけを新しい順に出し、一番下に古い課題の数と History への行を出す。絞っている間は数を出さない。List は古い片付いた課題を外し、下に出す課題を持つ古い親を残す（ADR-0059 受け入れ条件 7）', async () => {
  const tmp = await mkdtemp(path.join(os.tmpdir(), 'kanban-old-'));
  try {
    const root = `${tmp}/projects/sample-site`;
    const put = async (id, text) => { await mkdir(`${root}/kanban/issues/${id}`, { recursive: true }); await writeFile(`${root}/kanban/issues/${id}/issue.yaml`, text); };
    await mkdir(`${root}/kanban`, { recursive: true });
    await writeFile(`${root}/kanban/config.yaml`, 'version: 3\n');
    await put('S-0001', 'title: Open\nstatus: todo\n');
    await put('S-0002', `title: Done an hour ago\nstatus: done\nupdated: "${hoursAgo(1)}"\n`);
    await put('S-0003', `title: Done long ago\nstatus: done\nupdated: "${hoursAgo(30)}"\n`);
    await put('S-0004', `title: Done 23 hours ago\nstatus: done\nupdated: "${hoursAgo(23)}"\n`);
    await put('S-0005', `title: Old parent\nstatus: done\nupdated: "${hoursAgo(48)}"\n`);
    await put('S-0006', 'title: Open child\nstatus: doing\nparent: S-0005\n');
    await put('S-0007', `title: Old child\nstatus: done\nparent: S-0005\nupdated: "${hoursAgo(40)}"\n`);
    // Unquoted: js-yaml reads it as a Date.
    await put('S-0008', `title: Done two hours ago\nstatus: done\nupdated: ${hoursAgo(2)}\n`);
    // No time: counted as old.
    await put('S-0009', 'title: Done without a time\nstatus: done\n');
    const calls = [];
    const { b, cx, clock, settle, show, draw, click } = await boardAt(root, {
      readTextFile: async () => { throw new Error('read without the fixed script'); },
      watchFolder: async () => { throw new Error('no watching here'); },
      exec: async (cmd, a, opts = {}) => {
        calls.push([cmd, a[0], a[1]]);
        // A cell whose andon has no `issue board` (nor anything else here): it refuses what it doesn't know.
        if (cmd === 'andon') return { code: 2, stdout: '', stderr: `andon: unknown command "${a[0]}"` };
        if (cmd === 'git') return { code: 128, stdout: '', stderr: 'not a git repository' };
        // The board looks above the project too; above tmp is the real machine, so nothing is there.
        if (a.slice(3).some((x) => x.startsWith('/') && !`${x}/`.startsWith(`${tmp}/`))) return { code: 0, stdout: '', stderr: '' };
        const r = spawnSync(cmd, a, { cwd: opts.cwd, encoding: 'utf8' });
        return { code: r.status, stdout: r.stdout, stderr: r.stderr };
      },
    });
    b.refresh(cx);
    await settle();
    assert.equal(b.failure, null, `ボードが読めない: ${JSON.stringify(b.failure)}`);
    assert.equal(b.data.tasks.length, 9, '決まったシェルの文で全部の課題を読んでいない');
    assert.ok(calls.some(([c, x]) => c === 'sh' && x === '-c'), '決まったシェルの文を呼んでいない');
    const cards = (tree, col) => idsUnder(byId(tree, `wb-cards-${col}`), 'wb-card-');
    let tree = draw();
    assert.deepEqual(cards(tree, 'done'), ['wb-card-sample-site/S-0002', 'wb-card-sample-site/S-0008', 'wb-card-sample-site/S-0004'],
      'Done の列が 24 時間のうちの課題を新しい順に出していない');
    assert.deepEqual(cards(tree, 'todo'), ['wb-card-sample-site/S-0001']);
    assert.deepEqual(cards(tree, 'doing'), ['wb-card-sample-site/S-0006'], 'ほかの列が変わった');
    const doneCol = byId(tree, 'wb-col-done');
    assert.ok(textIn(doneCol).includes('3'), `Done の見出しの数が列の枚数でない: ${textIn(doneCol)}`);
    assert.deepEqual(textIn(byId(tree, 'wb-older')), ['4 older · History'], '一番下の行に古い課題の数が無い');
    assert.equal(last(doneCol, 'child'), byId(tree, 'wb-older'), '古い課題の行が Done の列の一番下に無い');
    assert.equal(idsUnder(tree, 'wb-older').length, 1, '古い課題の行が Done の列のほかにも出た');
    // Filtered, the whole project's count would mislead: the row has no number.
    b.filter = 'S-000';
    tree = draw();
    assert.deepEqual(textIn(byId(tree, 'wb-older')), ['Older · History'], '絞っている間に数を出した');
    assert.equal(cards(tree, 'done').length, 3);
    b.filter = '';
    // List: no old done issue, but the old parent heads what is open under it.
    b.view = 'list';
    tree = draw();
    assert.deepEqual(idsUnder(tree, 'wb-row-'), ['S-0001', 'S-0002', 'S-0004', 'S-0005', 'S-0006', 'S-0008'].map((id) => `wb-row-sample-site/${id}`),
      'List が古い片付いた課題を外していないか、下に開いた課題を持つ古い親を外した');
    b.view = 'board';
    click(byId(draw(), 'wb-older'));
    assert.equal(b.view, 'history', '一番下の行で History に替わらない');
    // Nothing old (the clock before every time, the issue without one gone): no row.
    clock.t = NOW - 100 * 3600 * 1000;
    show(b.data.ledgers[0], b.data.tasks.filter((x) => x.id !== 'S-0009'));
    b.view = 'board';
    tree = draw();
    assert.equal(byId(tree, 'wb-older'), undefined, '古い課題が無いのに行を出した');
    assert.equal(cards(tree, 'done').length, 6, '線の内側の片付いた課題を外した');
  } finally {
    await rm(tmp, { recursive: true, force: true });
  }
});

await check('kanban-board: Flow は、片付いていない子を持つ古い片付いた親の行と、その下の古い片付いた子の薄い行を出す。Board と List の 24 時間の線は Flow に当てない（ADR-0059 受け入れ条件 8）', async () => {
  const ledger = ledgerOf('sample-site');
  const { b, show, draw } = await boardAt(ledger.root);
  show(ledger, [
    issueOf('sample-site', 'S-0001', { status: 'done', updated: hoursAgo(48) }),
    issueOf('sample-site', 'S-0002', { status: 'doing', parent: 'S-0001' }),
    issueOf('sample-site', 'S-0003', { status: 'done', parent: 'S-0001', updated: hoursAgo(40) }),
    issueOf('sample-site', 'S-0004', { status: 'done', updated: hoursAgo(50) }),
  ]);
  b.view = 'flow';
  const tree = draw();
  assert.ok(byId(tree, 'wb-flow'), 'Flow を描いていない');
  assert.deepEqual(idsUnder(tree, 'wb-flow-task:'), ['S-0001', 'S-0002', 'S-0003'].map((id) => `wb-flow-task:sample-site/${id}`),
    'Flow が古い親か古い子を外した（または近くに開いた課題の無い S-0004 を出した）');
  const faded = (id) => args(byId(tree, `wb-flow-task:sample-site/${id}`), 'opacity').some(([o]) => o === 0.5);
  assert.ok(faded('S-0003') && faded('S-0001'), '古い片付いた行が薄くない');
  assert.ok(!faded('S-0002'), '開いた課題が薄い');
  b.view = 'board';
  assert.deepEqual(idsUnder(byId(draw(), 'wb-cards-done'), 'wb-card-'), [], 'Board の Done の列に古い課題が出た');
});

await check('kanban-board: History は片付いた課題を新しい順に 1 列で、最初は 200 件、Load older で 400 件出し、2,000 件で止めて / で探すよう伝える。戻った道では / と Enter で持っている片付いた課題の全部から絞る。キー v は Board・List・Flow・History の順に回る（ADR-0059 受け入れ条件 9）', async () => {
  const ledger = ledgerOf('sample-site');
  const id = (n) => `S-${String(n).padStart(4, '0')}`;
  // S-0450 is the newest, S-0001 the oldest; S-0020 alone says "signing".
  const done = (count) => Array.from({ length: count }, (_, i) => issueOf('sample-site', id(i + 1),
    { status: 'done', updated: hoursAgo(count + 1 - (i + 1)), profile: 'claude', ...(i + 1 === 20 ? { title: 'Rotate the signing key' } : {}) }));
  const { b, show, draw, click, press } = await boardAt(ledger.root);
  show(ledger, [...done(450), issueOf('sample-site', 'S-0451', { status: 'todo' })]);
  let tree = draw();
  click(byId(tree, 'wb-view-history'));
  assert.equal(b.view, 'history', 'History のボタンで替わらない');
  const rows = (t) => idsUnder(t, 'wb-hist-').map((x) => x.replace('wb-hist-sample-site/', ''));
  tree = draw();
  assert.ok(byId(tree, 'wb-history'), 'History を描いていない');
  assert.deepEqual(rows(tree), Array.from({ length: 200 }, (_, i) => id(450 - i)), '最初の 200 件が新しい順でない');
  const first = textIn(byId(tree, 'wb-hist-sample-site/S-0450'));
  assert.equal(first[0], 'S-0450');
  assert.match(first[1], /^\d{4}-\d\d-\d\d \d\d:\d\d$/, `行に片付いた日時が無い: ${first}`);
  assert.ok(first.includes('claude'), '行にプロファイルが無い');
  click(byId(tree, 'wb-load-older'));
  tree = draw();
  assert.equal(rows(tree).length, 400, 'Load older で 400 件にならない');
  assert.equal(rows(tree).at(-1), id(51));
  // While typing, / narrows the rows shown (S-0020 is past them); Enter looks through every done issue held.
  press('/');
  for (const ch of 'signing') press(ch);
  assert.deepEqual(rows(draw()), [], '打っている間に、出ていない行から探した');
  press('enter');
  assert.deepEqual(rows(draw()), ['S-0020'], 'Enter で持っている片付いた課題の全部から探していない');
  press('escape');
  assert.equal(rows(draw()).length, 400, 'Esc で絞り込みが外れない');
  click(byId(draw(), 'wb-hist-sample-site/S-0450'));
  assert.equal(b.openKey, 'sample-site/S-0450', '行を押して詳細が開かない');
  b.openKey = null; b.detail = null;
  // v goes Board → List → Flow → History → Board.
  b.view = 'board';
  const seen = [];
  for (let i = 0; i < 4; i++) { press('v'); seen.push(b.view); }
  assert.deepEqual(seen, ['list', 'flow', 'history', 'board']);
  // Past 2,000, no more Load older: one line says to look with /.
  show(ledger, done(2100));
  b.view = 'history'; b.historyLimit = 200;
  for (let i = 0; i < 9; i++) click(byId(draw(), 'wb-load-older'));
  tree = draw();
  assert.equal(rows(tree).length, 2000);
  assert.equal(byId(tree, 'wb-load-older'), undefined, '2,000 件を超えて増やせる');
  assert.deepEqual(textIn(byId(tree, 'wb-history-end')), ['Showing the newest 2000. Find older ones with /']);
});

await check('kanban-board: List・Flow・History を出している間は、j・k・h・l・矢印・Enter・g が見えない Board の選択を動かさず、課題を開かず、担当の端末に移らない。キーは受けて止める。Board では同じキーが今までどおり効き、v はどの表示でも効く', async () => {
  const ledger = ledgerOf('sample-site');
  const focused = [];
  const { b, cx, show, settle } = await boardAt(ledger.root, {
    agents: () => [{ address: 't1', status: 'working' }],
    run: (cmd, a) => focused.push([cmd, fromMod(a)]),
  });
  show(ledger, [
    issueOf('sample-site', 'S-0001', { status: 'todo' }),
    issueOf('sample-site', 'S-0002', { status: 'queued' }),
    issueOf('sample-site', 'S-0003', { status: 'queued', agent: 't1' }),
    issueOf('sample-site', 'S-0004', { status: 'queued' }),
    issueOf('sample-site', 'S-0005', { status: 'doing' }),
  ]);
  let stopped = 0;
  const press = (key) => b.key({ key, key_char: key.length === 1 ? key : '', modifiers: {} }, { ...cx, stop_propagation() { stopped++; } });
  // Queued's second card (S-0003, worked on in t1): every key below moves off it or acts on it.
  const pick = (view) => { b.view = view; b.selCol = 1; b.selRow = 1; b.openKey = null; b.detail = null; focused.length = 0; stopped = 0; };
  const KEYS = { j: [1, 2], down: [1, 2], k: [1, 0], up: [1, 0], h: [0, 0], left: [0, 0], l: [2, 0], right: [2, 0] };
  // On the Board the keys work as before: this is also what each check below would see without the guard.
  for (const [key, at] of Object.entries(KEYS)) {
    pick('board'); press(key);
    assert.deepEqual([b.selCol, b.selRow], at, `Board で ${key} の選択の動きが変わった`);
  }
  pick('board'); press('enter');
  assert.equal(b.openKey, 'sample-site/S-0003', 'Board で Enter が選んだ課題を開かない');
  pick('board'); press('g');
  assert.deepEqual(focused, [['agent.focus', { terminal: 't1' }]], 'Board で g が選んだ課題の担当の端末に移らない');
  for (const view of ['list', 'flow', 'history']) {
    for (const key of [...Object.keys(KEYS), 'enter', 'g']) {
      pick(view); press(key);
      assert.deepEqual([b.selCol, b.selRow], [1, 1], `${view} で ${key} が見えない Board の選択を動かした`);
      assert.equal(b.openKey, null, `${view} で ${key} が見えない Board の課題を開いた`);
      assert.deepEqual(focused, [], `${view} で ${key} が見えない Board の課題の担当の端末に移った`);
      assert.equal(b.view, view, `${view} で ${key} が表示を替えた`);
      assert.equal(stopped, 1, `${view} で ${key} を受けて止めていない`);
    }
    // Keys that do not depend on the view still work.
    pick(view); press('v');
    assert.equal(b.view, { list: 'flow', flow: 'history', history: 'board' }[view], `${view} で v が表示を回さない`);
  }
  await settle();
});

await check('kanban-board: 下のキーの案内は、Board では今までどおり h/l・j/k・Enter・g を出し、それらが効かない List・Flow・History では出さない。v・p・/・Esc はどの表示でも出す。キーボードを持たない間は出さない', async () => {
  const ledger = ledgerOf('sample-site');
  const { b, show, draw, settle } = await boardAt(ledger.root);
  show(ledger, [issueOf('sample-site', 'S-0001', { status: 'todo' })]);
  let focused = false;
  b.handle = { focus() {}, is_focused: () => focused };
  const keysOf = (view) => { b.view = view; return textIn(byId(draw(), 'wb-keys')).join(''); };
  // Every text on the screen, not only the line's: a hint left in another element or row shows too.
  const WORDS = ['h/l', 'j/k', 'Enter', 'go to agent', 'Esc close'];
  const leftIn = (view) => { b.view = view; const all = textIn(draw()).join('\n'); return WORDS.filter((w) => all.includes(w)); };
  for (const view of ['board', 'list', 'flow', 'history']) {
    assert.equal(keysOf(view), '', `${view} でキーボードを持たない間に案内を出した`);
    assert.deepEqual(leftIn(view), [], `${view} でキーボードを持たない間に画面のどこかに案内を出した`);
  }
  focused = true;
  const BOARD = 'h/l columns · j/k cards · Enter open · g go to agent · ';
  const REST = 'v board/list/flow/history · / filter · Esc close';
  for (const [plant, rest] of [[null, REST], ['/srv/plant', REST.replace(' · / filter', ' · p this project/all · / filter')]]) {
    b.plant = plant;
    assert.equal(keysOf('board'), BOARD + rest, `Board の案内が変わった（plant ${plant}）`);
    for (const view of ['list', 'flow', 'history']) {
      const keys = keysOf(view);
      assert.equal(keys, rest, `${view} の案内が効くキーだけでない（plant ${plant}）`);
      // The words the Board names for its own keys: none of them anywhere on another view's screen.
      assert.deepEqual(leftIn(view), ['Esc close'], `${view} の画面に Board のキーの案内が残った（plant ${plant}）`);
    }
    // When it would be seen: the same look finds every word on the Board (the check above can fail).
    assert.deepEqual(leftIn('board'), WORDS, `Board の画面に Board のキーの案内が無い（plant ${plant}）`);
  }
  b.plant = null;
  await settle();
});

// The board reading through `andon issue board` (ADR-0059 決めたこと 6・8・11, acceptance 10–11): the
// sample of acceptance 7, the screen it gives, and a fake cell whose andon answers as `reply` says.
const OLD_SAMPLE = {
  'S-0001': { title: 'Open', status: 'todo' },
  'S-0002': { title: 'Done an hour ago', status: 'done', updated: hoursAgo(1) },
  'S-0003': { title: 'Done long ago', status: 'done', updated: hoursAgo(30) },
  'S-0004': { title: 'Done 23 hours ago', status: 'done', updated: hoursAgo(23) },
  'S-0005': { title: 'Old parent', status: 'done', updated: hoursAgo(48) },
  'S-0006': { title: 'Open child', status: 'doing', parent: 'S-0005' },
  'S-0007': { title: 'Old child', status: 'done', parent: 'S-0005', updated: hoursAgo(40) },
  'S-0008': { title: 'Done two hours ago', status: 'done', updated: hoursAgo(2) },
  'S-0009': { title: 'Done without a time', status: 'done' },
};
const yamlOf = (fields) => Object.entries(fields).map(([k, v]) => `${k}: ${k === 'updated' ? `"${v}"` : v}\n`).join('');
// What `andon issue board` gives for the sample (ADR-0059 decision 7): the open, the recent done, the
// old parent of an open issue and the old child of that parent; 4 old done issues counted.
const boardOut = (project, extra = {}) => ({ code: 0, stderr: '', stdout: JSON.stringify({ version: 1, at: hoursAgo(0), project, done: 'done', since: hoursAgo(24),
  issues: ['S-0001', 'S-0002', 'S-0004', 'S-0005', 'S-0006', 'S-0007', 'S-0008'].map((id) => ({ id, ...OLD_SAMPLE[id] })), older: 4, ...extra }) });
async function oldCell({ files = true, reply = () => ({ code: 2, stdout: '', stderr: 'andon: unknown command "issue"' }), dir = 'projects', herdr = {} } = {}) {
  const tmp = await mkdtemp(path.join(os.tmpdir(), 'kanban-cmd-'));
  const root = `${tmp}/${dir}/sample-site`;
  await mkdir(`${root}/kanban`, { recursive: true });
  await writeFile(`${root}/kanban/config.yaml`, 'version: 3\n');
  if (files) for (const [id, f] of Object.entries(OLD_SAMPLE)) {
    await mkdir(`${root}/kanban/issues/${id}`, { recursive: true });
    await writeFile(`${root}/kanban/issues/${id}/issue.yaml`, yamlOf(f));
  }
  const calls = [];
  const cell = await boardAt(root, {
    readTextFile: async () => { throw new Error('read without the fixed script'); },
    watchFolder: async () => { throw new Error('no watching here'); },
    exec: async (cmd, a, opts = {}) => {
      calls.push([cmd, fromMod(a), opts.cwd]);
      if (cmd === 'andon') return reply(fromMod(a), opts);
      if (cmd === 'git') return { code: 128, stdout: '', stderr: 'not a git repository' };
      if (a.slice(3).some((x) => x.startsWith('/') && !`${x}/`.startsWith(`${tmp}/`))) return { code: 0, stdout: '', stderr: '' };
      const r = spawnSync(cmd, a, { cwd: opts.cwd, encoding: 'utf8' });
      return { code: r.status, stdout: r.stdout, stderr: r.stderr };
    },
    ...herdr,
  });
  // The fixed script that reads every issue.yaml (not the one that reads config.yaml).
  const listed = () => calls.filter(([c, a]) => c === 'sh' && String(a[1]).includes('/kanban/issues/*/')).length;
  const boardCalls = () => calls.filter(([c, a]) => c === 'andon' && a[0] === 'issue' && a[1] === 'board');
  return { ...cell, tmp, root, calls, listed, boardCalls, done: () => rm(tmp, { recursive: true, force: true }) };
}
// The screen of acceptance 7: Done holds the recent three newest first over "4 older · History"; List
// leaves the old done out but keeps the old parent of the open child.
function oldScreen({ b, draw }, why) {
  assert.equal(b.failure, null, `${why}: ボードが読めない: ${JSON.stringify(b.failure)}`);
  b.view = 'board';
  const tree = draw();
  assert.deepEqual(idsUnder(byId(tree, 'wb-cards-done'), 'wb-card-'), ['S-0002', 'S-0008', 'S-0004'].map((id) => `wb-card-sample-site/${id}`), `${why}: Done の列`);
  assert.deepEqual(idsUnder(byId(tree, 'wb-cards-todo'), 'wb-card-'), ['wb-card-sample-site/S-0001'], `${why}: To do の列`);
  assert.deepEqual(idsUnder(byId(tree, 'wb-cards-doing'), 'wb-card-'), ['wb-card-sample-site/S-0006'], `${why}: Doing の列`);
  assert.deepEqual(textIn(byId(tree, 'wb-older')), ['4 older · History'], `${why}: 一番下の行`);
  b.view = 'list';
  assert.deepEqual(idsUnder(draw(), 'wb-row-'), ['S-0001', 'S-0002', 'S-0004', 'S-0005', 'S-0006', 'S-0008'].map((id) => `wb-row-sample-site/${id}`), `${why}: List`);
  b.view = 'board';
}
const SINCE = hoursAgo(24);

await check('kanban-board: command の道で、andon issue board --json --since <24 時間前> をプロジェクトのフォルダで呼び、課題を読む決まったシェルの文を呼ばない。受け取った課題で戻った道と同じ Board と List を描き、Done の列の一番下の数は older の値（ADR-0059 受け入れ条件 10）', async () => {
  // No issue.yaml on disk: whatever the board shows came from andon.
  let cell = await oldCell({ files: false, reply: (a) => (a[1] === 'board' ? boardOut('sample-site') : { code: 2, stdout: '', stderr: '' }) });
  try {
    cell.b.refresh(cell.cx);
    await cell.settle();
    assert.deepEqual(cell.boardCalls(), [['andon', ['issue', 'board', '--json', '--since', SINCE, ], cell.root]], 'andon issue board の呼び方');
    assert.equal(cell.listed(), 0, '課題を読む決まったシェルの文を呼んだ');
    assert.equal(cell.b.data.tasks.length, 7, '受け取った課題を持っていない');
    oldScreen(cell, 'command の道');
    // The number under Done is andon's, not a count of what it sent.
    await cell.done();
    cell = await oldCell({ files: false, reply: (a) => (a[1] === 'board' ? boardOut('sample-site', { older: 565 }) : { code: 2, stdout: '', stderr: '' }) });
    cell.b.refresh(cell.cx);
    await cell.settle();
    assert.deepEqual(textIn(byId(cell.draw(), 'wb-older')), ['565 older · History'], 'Done の列の一番下の数が older の値でない');
    // A broken issue comes through as unreadable; an entry whose id names no single folder is dropped.
    await cell.done();
    const odd = JSON.parse(boardOut('sample-site').stdout);
    odd.issues.push({ id: 'S-0010', broken: 'symbolic link' }, { id: '../../etc', title: 'Not an issue', status: 'todo' }, { title: 'No id', status: 'todo' }, 'S-0011');
    cell = await oldCell({ files: false, reply: (a) => (a[1] === 'board' ? { code: 0, stdout: JSON.stringify(odd), stderr: '' } : { code: 2, stdout: '', stderr: '' }) });
    cell.b.refresh(cell.cx);
    await cell.settle();
    assert.deepEqual(fromMod(cell.b.data.tasks.map((x) => x.id)).sort(), ['S-0001', 'S-0002', 'S-0004', 'S-0005', 'S-0006', 'S-0007', 'S-0008', 'S-0010'], '形の違う課題の扱い');
    assert.ok(textIn(cell.draw()).some((x) => x.includes('S-0010 (symbolic link)')), '読めない課題を Unreadable に出していない');
  } finally {
    await cell.done();
  }
});

await check('kanban-board: command の道で、History を開くと andon issue history --json --limit 200 を呼んで出力の行を描き、Load older で --limit 400、/ のあと Enter で --match を付けて呼び直す。打っている間は呼ばない。プロジェクトの名前に含まれる文字では --match を付けない（ADR-0059 受け入れ条件 10）', async () => {
  const hist = (issues, more) => ({ code: 0, stderr: '', stdout: JSON.stringify({ version: 1, at: hoursAgo(0), project: 'sample-site', done: 'done', issues, more }) });
  const old = (n) => ({ id: `S-${String(n).padStart(4, '0')}`, title: `Old ${n}`, status: 'done', updated: hoursAgo(100 + n), profile: 'claude' });
  const cell = await oldCell({ files: false, reply: (a) => {
    if (a[1] === 'board') return boardOut('sample-site');
    const m = a.indexOf('--match');
    if (m >= 0) return hist([{ ...old(120), title: 'Rotate the signing key' }], 0);
    return hist(Array.from({ length: 3 }, (_, i) => old(101 + i)), 900);
  } });
  const { b, cx, settle, draw, click, press } = cell;
  try {
    b.refresh(cx);
    await settle();
    const histCalls = () => cell.calls.filter(([c, a]) => c === 'andon' && a[1] === 'history').map(([, a, cwd]) => [a, cwd]);
    assert.deepEqual(histCalls(), [], 'History を開く前に andon issue history を呼んだ');
    click(byId(draw(), 'wb-view-history'));
    draw();
    await settle();
    assert.deepEqual(histCalls(), [[['issue', 'history', '--json', '--limit', '200', ], cell.root]], 'History を開いて呼んだ形');
    const rows = () => idsUnder(draw(), 'wb-hist-').map((x) => x.replace('wb-hist-sample-site/', ''));
    assert.deepEqual(rows(), ['S-0101', 'S-0102', 'S-0103'], 'andon issue history の行を新しい順に描いていない');
    click(byId(draw(), 'wb-hist-sample-site/S-0102'));
    assert.equal(b.openKey, 'sample-site/S-0102', 'History の行を押して開かない');
    assert.ok(byId(draw(), 'wb-detail'), 'History の行の詳細が出ない');
    b.openKey = null; b.detail = null;
    // more: what andon didn't send is there to load.
    click(byId(draw(), 'wb-load-older'));
    draw();
    await settle();
    assert.deepEqual(histCalls().at(-1), [['issue', 'history', '--json', '--limit', '400', ], cell.root], 'Load older で 400 件を呼んでいない');
    const before = histCalls().length;
    press('/');
    for (const ch of 'signing') { press(ch); draw(); }
    await settle();
    assert.equal(histCalls().length, before, '打っている間に呼んだ');
    press('enter');
    draw();
    await settle();
    assert.deepEqual(histCalls().at(-1), [['issue', 'history', '--json', '--limit', '400', '--match', 'signing', ], cell.root], 'Enter で --match を付けて呼んでいない');
    assert.deepEqual(rows(), ['S-0120'], '--match の出力を描いていない');
    // Text in the project's name matches every issue of it: asked without --match.
    press('/');
    for (const ch of 'sample') press(ch);
    press('enter');
    draw();
    await settle();
    assert.deepEqual(histCalls().at(-1)[0], ['issue', 'history', '--json', '--limit', '400'], 'プロジェクトの名前に含まれる文字で --match を付けた');
    // At each read of the ledger while History is shown, History is asked again.
    const n = histCalls().length;
    b.refresh(cx);
    await settle();
    assert.equal(histCalls().length, n + 1, '読み直しで History を呼び直していない');
  } finally {
    await cell.done();
  }
});

await check('kanban-board: andon issue board が失敗する・0 でない終了コード・JSON でない・version 2・issues が無い・違う project のどれでも、決まったシェルの文で読み、戻った道と同じ画面になる（ADR-0059 受け入れ条件 11）', async () => {
  const out = (o) => ({ code: 0, stdout: JSON.stringify(o), stderr: '' });
  const good = JSON.parse(boardOut('sample-site').stdout);
  const { issues: _gone, ...noIssues } = good;
  for (const [why, reply] of [
    ['exec が失敗する', () => { throw new Error('spawn andon ENOENT'); }],
    ['0 でない終了コード', () => ({ code: 1, stdout: JSON.stringify(good), stderr: 'andon issue board: failed' })],
    ['JSON でない', () => ({ code: 0, stdout: 'not json', stderr: '' })],
    ['version 2', () => out({ ...good, version: 2 })],
    ['issues が無い', () => out(noIssues)],
    ['違う project', () => out({ ...good, project: 'other-site' })],
  ]) {
    const cell = await oldCell({ reply: (a) => (a[1] === 'board' ? reply() : { code: 2, stdout: '', stderr: '' }) });
    try {
      cell.b.refresh(cell.cx);
      await cell.settle();
      assert.equal(cell.boardCalls().length, 1, `${why}: andon issue board を先に呼んでいない`);
      assert.equal(cell.listed(), 1, `${why}: 決まったシェルの文で読んでいない`);
      assert.equal(cell.b.data.tasks.length, 9, `${why}: 全部の課題を読んでいない`);
      oldScreen(cell, why);
      // Refused or the wrong shape is not remembered: the next read asks first again.
      cell.b.refresh(cell.cx);
      await cell.settle();
      assert.equal(cell.boardCalls().length, 2, `${why}: 次の見回りで先に呼んでいない`);
    } finally {
      await cell.done();
    }
  }
});

await check('kanban-board: 返らない andon issue board のもとでは 3 秒のうちに決まったシェルの文で読み終え、次の見回りでは呼ばない。5 分たてばまた呼ぶ。手元が Windows の設定では呼ばない（ADR-0059 受け入れ条件 11）', async () => {
  const cell = await oldCell({ reply: (a) => (a[1] === 'board' ? new Promise(() => {}) : { code: 2, stdout: '', stderr: '' }) });
  try {
    const started = Date.now();
    cell.b.refresh(cell.cx);
    await Promise.race([cell.settle(), new Promise((r) => setTimeout(r, 3000))]);
    assert.ok(Date.now() - started < 3000, `読み終えるのに ${Date.now() - started} ms かかった`);
    assert.equal(cell.b.reading, false, '返らない andon issue board で読みが止まった');
    assert.equal(cell.listed(), 1, '決まったシェルの文で読んでいない');
    oldScreen(cell, '返らない');
    cell.b.refresh(cell.cx);
    await cell.settle();
    assert.equal(cell.boardCalls().length, 1, '返らなかった次の見回りで呼んだ');
    assert.equal(cell.listed(), 2, '次の見回りで決まったシェルの文で読んでいない');
    cell.clock.t += 5 * 60 * 1000;
    cell.b.refresh(cell.cx);
    await Promise.race([cell.settle(), new Promise((r) => setTimeout(r, 3000))]);
    assert.equal(cell.boardCalls().length, 2, '5 分たっても呼ばない');
  } finally {
    cell.clock.t = NOW;
    await cell.done();
  }
  // This computer with Windows: the board reads the files itself and never calls andon issue board;
  // another machine from Windows still does.
  const calls = [];
  const { b } = await boardAt('C:/cell/projects/sample-site', { window: () => ({ platform: 'windows' }),
    exec: async (cmd, a) => { calls.push([cmd, fromMod(a)]); return boardOut('sample-site'); } });
  b.hung ??= new Map();
  assert.equal(await b.readBoard('C:/cell/projects/sample-site', null, null), null, '手元が Windows で command の道を使った');
  assert.deepEqual(calls, [], '手元が Windows で andon issue board を呼んだ');
  assert.ok(await b.readBoard('/cell/projects/sample-site', 'cell-machine', null), 'Windows からほかのマシンでは呼ばない');
  assert.deepEqual(calls.map(([c, a]) => [c, a[0], a[1]]), [['andon', 'issue', 'board']]);
});

await check('kanban-board: command の道で History の呼び出しが使えない（断る・形が違う・more が無い・返らない）ときは、そのプロジェクトの課題を決まったシェルの文で全部読んで History を作る（ADR-0059 決めたこと 11）', async () => {
  const good = (issues, more) => ({ code: 0, stderr: '', stdout: JSON.stringify({ version: 1, at: hoursAgo(0), project: 'sample-site', done: 'done', issues, more }) });
  for (const [why, reply] of [
    ['断る', () => ({ code: 1, stdout: '', stderr: 'andon issue history: failed' })],
    ['version 2', () => ({ ...good([], 0), stdout: JSON.stringify({ version: 2, project: 'sample-site', issues: [], more: 0 }) })],
    ['more が無い', () => ({ ...good([], 0), stdout: JSON.stringify({ version: 1, project: 'sample-site', done: 'done', issues: [] }) })],
    ['more が負', () => good([], -1)],
    ['返らない', () => new Promise(() => {})],
  ]) {
    const cell = await oldCell({ reply: (a) => (a[1] === 'board' ? boardOut('sample-site') : a[1] === 'history' ? reply() : { code: 2, stdout: '', stderr: '' }) });
    try {
      cell.b.refresh(cell.cx);
      await cell.settle();
      assert.equal(cell.listed(), 0, `${why}: Board を決まったシェルの文で読んだ`);
      cell.b.view = 'history';
      cell.draw();
      await Promise.race([cell.settle(), new Promise((r) => setTimeout(r, 3000))]);
      const rows = idsUnder(cell.draw(), 'wb-hist-').map((x) => x.replace('wb-hist-sample-site/', ''));
      assert.deepEqual(rows, ['S-0002', 'S-0008', 'S-0004', 'S-0003', 'S-0007', 'S-0005', 'S-0009'], `${why}: History が全部の片付いた課題でない`);
      assert.equal(cell.listed(), 1, `${why}: History のために決まったシェルの文で読んでいない`);
    } finally {
      await cell.done();
    }
  }
});

await check('kanban-board: command の道で、repo が 2 つのプロジェクトをチップで 1 つの repo に絞った History は、その repo を --match で聞く（/ の文字が無いとき）', async () => {
  const hist = (issues) => ({ code: 0, stderr: '', stdout: JSON.stringify({ version: 1, at: hoursAgo(0), project: 'sample-site', done: 'done', issues, more: 0 }) });
  const x = (n, repo) => ({ id: `S-${String(n).padStart(4, '0')}`, title: `Done ${n}`, status: 'done', repo, updated: hoursAgo(100 + n) });
  const cell = await oldCell({ files: false, reply: (a) => {
    if (a[1] === 'board') return boardOut('sample-site');
    // The newest 200 of the whole project are all the other repo's; the picked repo's come only when asked.
    return a.includes('github.com/sample/sample-site') ? hist([x(301, 'github.com/sample/sample-site')]) : hist(Array.from({ length: 3 }, (_, i) => x(201 + i, 'github.com/sample/other')));
  } });
  try {
    await writeFile(`${cell.root}/kanban/config.yaml`, 'version: 3\nrepos: [github.com/sample/sample-site, github.com/sample/other]\n');
    cell.b.refresh(cell.cx);
    await cell.settle();
    cell.b.pick = 'github.com/sample/sample-site';
    cell.b.view = 'history';
    cell.draw();
    await cell.settle();
    const hc = cell.calls.filter(([c, a]) => c === 'andon' && a[1] === 'history').map(([, a]) => a);
    assert.deepEqual(hc.at(-1), ['issue', 'history', '--json', '--limit', '200', '--match', 'github.com/sample/sample-site'], 'チップの repo を --match で聞いていない');
    assert.deepEqual(idsUnder(cell.draw(), 'wb-hist-'), ['wb-hist-sample-site/S-0301'], 'チップの repo の行が出ない');
  } finally {
    await cell.done();
  }
});

await check('kanban-board: --project はセルの /workspace/projects/<名前> にだけ付き、ほかの projects/ には付かない（Go の側は --project をセルの置き場で読む）', async () => {
  const ns = await load(`${HOST}/kanban-board`, { exec: async () => ({}), readTextFile: async () => null, window: () => ({}) });
  assert.deepEqual(fromMod(ns.projectArgs('/workspace/projects/sample-site')), ['--project', 'sample-site']);
  assert.deepEqual(fromMod(ns.projectArgs('/workspace/projects/sample-site/')), ['--project', 'sample-site']);
  for (const root of ['/tmp/x/projects/sample-site', '/workspace/.worktrees/cell/projects/sample-site', '/workspace/projects/Sample', '/workspace/sample-site', '/workspace/projects/a/projects/b'])
    assert.deepEqual(fromMod(ns.projectArgs(root)), [], `${root} に --project を付けた`);
  // The call itself, for a project in the cell on its machine (ADR-0059 acceptance 10).
  const calls = [];
  const { b } = await boardAt('/workspace/projects/sample-site', { exec: async (cmd, a, opts = {}) => { calls.push([cmd, fromMod(a), opts.cwd]); return boardOut('sample-site'); } });
  assert.ok(await b.readBoard('/workspace/projects/sample-site', 'cell-machine', null), 'セルのプロジェクトの出力を受けていない');
  assert.deepEqual(calls, [['andon', ['issue', 'board', '--json', '--since', SINCE, '--project', 'sample-site'], '/workspace/projects/sample-site']], 'セルのプロジェクトに --project を付けていない');
});

await check('kanban-board: andon issue board の older が無い・負・文字列なら形が違うとして決まったシェルの文で読む。同じ id が 2 つ来ても 1 つにして描き、updated の無い片付いた課題は older に足して数える', async () => {
  const good = JSON.parse(boardOut('sample-site').stdout);
  const { older: _o, ...noOlder } = good;
  for (const [why, o] of [['older が無い', noOlder], ['older が負', { ...good, older: -1 }], ['older が文字列', { ...good, older: '4' }]]) {
    const cell = await oldCell({ reply: (a) => (a[1] === 'board' ? { code: 0, stdout: JSON.stringify(o), stderr: '' } : { code: 2, stdout: '', stderr: '' }) });
    try {
      cell.b.refresh(cell.cx);
      await cell.settle();
      assert.equal(cell.listed(), 1, `${why}: 決まったシェルの文で読んでいない`);
      oldScreen(cell, why);
    } finally {
      await cell.done();
    }
  }
  // Duplicates (X twice, the second its own child): one X, and List and Flow draw.
  const dup = { ...good, issues: [...good.issues, { id: 'S-0001', title: 'Again', status: 'todo', parent: 'S-0001' }] };
  let cell = await oldCell({ files: false, reply: (a) => (a[1] === 'board' ? { code: 0, stdout: JSON.stringify(dup), stderr: '' } : { code: 2, stdout: '', stderr: '' }) });
  try {
    cell.b.refresh(cell.cx);
    await cell.settle();
    assert.equal(cell.b.data.tasks.filter((x) => x.id === 'S-0001').length, 1, '同じ id を 2 つ持った');
    assert.equal(cell.b.data.tasks.find((x) => x.id === 'S-0001').title, 'Open', '先の課題を残していない');
    for (const v of ['list', 'flow']) { cell.b.view = v; cell.draw(); }
  } finally {
    await cell.done();
  }
  // What andon really sends: a done issue without `updated` sits inside the line and isn't in older.
  // The board counts it as old, so it is added: the same "4 older" as the fixed scripts.
  const real = { ...good, issues: [...good.issues, { id: 'S-0009', ...OLD_SAMPLE['S-0009'] }], older: 3 };
  cell = await oldCell({ files: false, reply: (a) => (a[1] === 'board' ? { code: 0, stdout: JSON.stringify(real), stderr: '' } : { code: 2, stdout: '', stderr: '' }) });
  try {
    cell.b.refresh(cell.cx);
    await cell.settle();
    oldScreen(cell, 'updated の無い片付いた課題');
  } finally {
    await cell.done();
  }
});

await check('kanban-board: command の道で、課題自身の broken が偽（false・0・空の文字）なら読める課題として欄と表示先を保ち、真なら読めない課題にする。戻った道と同じ', async () => {
  const good = JSON.parse(boardOut('sample-site').stdout);
  const issues = good.issues.map((x) => (x.id === 'S-0001' ? { ...x, broken: false } : x.id === 'S-0002' ? { ...x, broken: 0 } : x.id === 'S-0006' ? { ...x, broken: '' } : x));
  issues.push({ id: 'S-0010', title: 'Says broken', status: 'todo', broken: true });
  const cell = await oldCell({ files: false, reply: (a) => (a[1] === 'board' ? { code: 0, stdout: JSON.stringify({ ...good, issues }), stderr: '' } : { code: 2, stdout: '', stderr: '' }) });
  try {
    cell.b.refresh(cell.cx);
    await cell.settle();
    assert.equal(cell.b.data.tasks.find((x) => x.id === 'S-0001')?.title, 'Open', 'broken: false の課題の欄が失われた');
    oldScreen(cell, '偽の broken');
    assert.ok(textIn(cell.draw()).some((x) => x.includes('S-0010 (true)')), '真の broken を読めない課題にしていない');
  } finally {
    await cell.done();
  }
  // The fixed scripts read the same issue.yaml the same way.
  const files = await oldCell();
  try {
    await writeFile(`${files.root}/kanban/issues/S-0001/issue.yaml`, 'title: Open\nstatus: todo\nbroken: false\n');
    files.b.refresh(files.cx);
    await files.settle();
    oldScreen(files, '戻った道の偽の broken');
  } finally {
    await files.done();
  }
});

// What kanban-board runs (ADR-0042 acceptance 12): the programs named in its exec() calls, against a
// fixed list. Nothing that writes the ledger, no network.
await check('kanban-board: exec を空白や別名で呼ばず、呼び先は決まった名前だけ（andon は waiting --json・issue board・issue history だけ）。README の What it runs に 3 つの andon の行がある（ADR-0042 受け入れ条件 12・ADR-0059 受け入れ条件 12）', async () => {
  const src = await readFile(`${HOST}/kanban-board/main.js`, 'utf8');
  const programs = new Set();
  const calls = [...src.matchAll(/\bexec\s*\(([^,]+),/g)].map((m) => m[1]);
  // exec only as a call (and the import): handed on under another name, its calls would not be seen.
  const other = src.split('\n').filter((l) => !/^import .* from "herdr";$/.test(l)).join('\n').match(/\bexec\b(?!\s*\(|'s)/g);
  assert.equal(other, null, `exec を呼び出しのほかで使っている: ${other}`);
  assert.ok(calls.length >= 6, `exec の呼び出しを拾えていない: ${calls}`);
  for (const first of calls) {
    // The programs, not what a ternary compares (`platform === "windows" ? "explorer.exe" : …`).
    const names = [...first.replace(/===\s*"[^"]*"/g, '').matchAll(/"([^"]+)"/g)].map((m) => m[1]);
    assert.ok(names.length, `呼び先が文字列でない exec がある: exec(${first}`);
    names.forEach((n) => programs.add(n));
  }
  assert.deepEqual([...programs].sort(), ['andon', 'explorer.exe', 'git', 'ls', 'open', 'powershell', 'sh', 'xdg-open']);
  const andon = [...src.matchAll(/\bexec\s*\(\s*"andon",\s*(\[[^\]]*\])/g)].map((m) => m[1]);
  assert.deepEqual(andon, ['["waiting", "list", "--json"]', '["issue", "board", "--json", "--since", since, ...projectArgs(root)]',
    '["issue", "history", "--json", "--limit", String(limit), ...text, ...projectArgs(root)]'], `andon の呼び方: ${andon}`);
  // What the spread arguments can be: --project <slug> and --match <text>, nothing that writes.
  assert.match(src, /const m = root\.match\(CELL_PROJECT\);\n  return m \? \["--project", m\[1\]\] : \[\];/, 'projectArgs が --project のほかを渡しうる');
  assert.match(src, /const text = match && [^\n]* \? \["--match", match\] : \[\];/, 'History の text が --match のほかを渡しうる');
  assert.doesNotMatch(src, /\bfetch\(|XMLHttpRequest|WebSocket|from "(node:)?(http|https|net)"/, 'ネットワークを使う');
  const readme = await readFile(`${HOST}/kanban-board/README.md`, 'utf8');
  assert.match(readme, /^\| `exec\("andon", \["waiting", "list", "--json"\], \{cwd: <project>, on\}\)`/m, 'README の What it runs に andon waiting list の行が無い');
  assert.match(readme, /^\| `exec\("andon", \["issue", "board", "--json", "--since", <a day ago>, "--project", <slug>\], \{cwd: <project>, on, timeout: 2000\}\)`/m, 'README の What it runs に andon issue board の行が無い');
  assert.match(readme, /^\| `exec\("andon", \["issue", "history", "--json", "--limit", <n>, "--match", <text>, "--project", <slug>\], \{cwd: <project>, on, timeout: 2000\}\)`/m, 'README の What it runs に andon issue history の行が無い');
});

// The inbox reading owner waits (ADR-0043): a fake exec answers `andon waiting list --json --project <slug>`,
// a fake clock moves the 10-second window, and copies can share one store as the App's shared() does.
const T0 = Date.parse('2026-11-21T12:00:00Z');
const waitOut = (project, items) => ({ code: 0, stdout: JSON.stringify({ version: 1, at: '2026-11-21T12:00:00Z', project,
  slots: { limit: 4, working: 1, waiting: items.length, free: 3 }, items }), stderr: '' });
const wait = (kind, id, since) => ({ kind, id, title: `title of ${id}`, since, holds: [] });
const PANE_LAYOUT = { id: 'root', children: [{ id: 'panel', children: [{ id: 'panel-body', type: 'stack', children: [{ id: 'waiting', type: 'block', content: { mod: 'waiting' } }] }] }] };
async function inboxCell(state, { store = {}, clock = { t: T0 }, reply = (a) => waitOut(a.at(-1), state.items?.[a.at(-1)] ?? []), layoutTree = null, ui = recordingUi(), calls = { exec: [], run: [] } } = {}) {
  const FakeDate = class extends Date { static now() { return clock.t; } };
  const ns = await load(`${HOST}/inbox`, {
    agents: () => state.agents ?? [], terminals: () => state.terms ?? [], spaces: () => [], panes: () => [], machines: () => state.machines ?? [],
    focused: () => state.focused ?? null, theme: () => THEME, setAgentOrder: () => {}, nextCommand: () => new Promise(() => {}),
    shared: (k) => store[k] ?? null, setShared: (k, val) => { store[k] = JSON.parse(JSON.stringify(val)); calls.puts = [...(calls.puts ?? []), [k, store[k]]]; },
    run: (cmd, a) => calls.run.push([cmd, JSON.parse(JSON.stringify(a))]),
    exec: async (cmd, a, opts = {}) => { calls.exec.push([cmd, [...a], { on: opts.on ?? null }]); calls.timeouts = [...(calls.timeouts ?? []), opts.timeout]; return reply(a, opts); },
    layout: () => layoutTree,
    hc: () => { throw new Error('the inbox called hc'); }, notify: () => { throw new Error('the inbox posted a notification'); },
  }, ui, { Date: FakeDate });
  const v = new ns.default();
  const pending = [], timers = [];
  let track = false;
  const cx = { focus_handle: () => ({ focus() {}, is_focused: () => false }), timer: { every: (ms, fn) => timers.push([ms, fn]), after() {} },
    spawn: (fn) => { const p = fn(cx); if (track) pending.push(p); return p; }, notify() {}, stop_propagation() {} };
  v.init({}, cx);
  track = true;
  const settle = async () => { while (pending.length) await pending.shift(); };
  // A render (what a terminal's change brings), then the reads it started.
  const look = async () => { v.render(cx); await settle(); return v.model(); };
  const tick = async () => { for (const [, fn] of timers) fn(cx); await settle(); return v.model(); };
  // Stop waiting for reads that never come back (a hung call).
  const forget = () => { pending.length = 0; };
  return { v, calls, store, clock, cx, look, tick, timers, forget, draw: () => v.render(cx) };
}
const cos = (address, project, status = 'idle', extra = {}) => sampleTerm(address, status, { project, role: 'chief-of-staff' }, extra);
const ce = (address, project, status = 'idle', extra = {}) => sampleTerm(address, status, { project, role: 'chief-engineer', issue: 'S-0009', title: 'Design' }, extra);
const plain = (x) => JSON.parse(JSON.stringify(x));
// What the lantern counted, without what only dates the value (checked here).
const lampOf = (store) => {
  const { version, at, ...counted } = plain(store['inbox.lamp']);
  assert.equal(version, 2, 'inbox.lamp に version の 2 が無い');
  assert.equal(typeof at, 'number', 'inbox.lamp に数の at が無い');
  return counted;
};
const lit = (store) => store['inbox.lantern'] ?? null;
const LAMP0 = { light: null, failed: 0, blocked: 0, merge: 0, decision: 0, task: 0, later: 0, reply: 0, unread: 0, unreadable: 0 };

// 未読の返事は灯りに数えず（ADR-0043 決めたこと 2）、Projects の行の未読の印にし（ADR-0043 決めたこと 5）、ラベルを読まない（ADR-0043 決めたこと 6）
await check('inbox: オーナー待ちを読めているプロジェクトでは、役の返事は Needs you に出ず Projects の行の未読の印になり、行燈は消灯のまま。見ると消え、ペインの無い役は開いた turn の間は付かない。news.replied の有無で変わらない（ADR-0043 受け入れ条件 1・6）', async () => {
  const state = { terms: [cos('cell/t1', 'sample-site'), ce('cell/t2', 'sample-site')], machines: [{ name: 'cell' }], items: { 'sample-site': [] } };
  const { v, store, look, draw } = await inboxCell(state);
  let m = await look();
  assert.deepEqual(lampOf(store), LAMP0);
  // 1. The Chief of Staff's unseen reply: Projects, an unread mark, the lantern unlit.
  state.terms[0].status = 'done';
  m = await look();
  assert.ok(!m.needs.some((i) => i.address === 'cell/t1'), '役の返事が Needs you に出た');
  const row = m.projects.find((i) => i.address === 'cell/t1');
  assert.ok(row?.unread && !row.reply && row.kind === null, `未読の印が付かない: ${JSON.stringify(row)}`);
  assert.equal(lit(store), null, '返事で行燈が灯った');
  assert.deepEqual(lampOf(store), { ...LAMP0, unread: 1 });
  const mark = v.mark(THEME, row);
  assert.equal(last(mark, 'id'), 'unread-cell/t1');
  assert.deepEqual(colors(mark), [THEME.muted], '未読の印が muted の点でない');
  assert.ok(!colors(draw()).includes(AMBER), '琥珀を塗った');
  // 2. The same with the label the dispatcher writes for an acknowledged turn.
  state.terms[0].labels['news.replied'] = '0';
  m = await look();
  assert.ok(m.projects.find((i) => i.address === 'cell/t1')?.unread, 'news.replied で未読の印が消えた');
  // 3. A Chief Engineer's reply too.
  state.terms[1].status = 'done';
  m = await look();
  assert.ok(m.projects.find((i) => i.address === 'cell/t2')?.unread && lit(store) === null);
  assert.equal(lampOf(store).unread, 2);
  // 4. Looked at (Herdr turns done into idle): the mark goes.
  state.terms[0].status = 'idle';
  state.terms[1].status = 'idle';
  m = await look();
  assert.ok(!m.projects.some((i) => i.unread), '見たのに印が残る');
  // 5. A paneless role: opening it is looking, for that turn.
  state.terms[0].status = 'done';
  m = await look();
  v.open(m.projects.find((i) => i.address === 'cell/t1'));
  m = await look();
  assert.ok(!m.projects.find((i) => i.address === 'cell/t1').unread, '開いた turn で印が付いたまま');
  state.terms[0].turn = 2;
  assert.ok((await look()).projects.find((i) => i.address === 'cell/t1').unread, '次の turn で印が付かない');
});

// 灯りは消灯・琥珀・赤の 3 つ（ADR-0043 決めたこと 2）。止まった端末で琥珀（ADR-0043 決めたこと 3 の生きている所）
await check('inbox: オーナー待ちを読めていても、止まった端末（permission・question・auth・種類なし）は琥珀、失敗は赤、両方なら赤（ADR-0043 受け入れ条件 2・6）', async () => {
  const state = { terms: [cos('cell/t1', 'sample-site'),
    sampleTerm('cell/t2', 'blocked', { project: 'sample-site', issue: 'S-0002' }, { report: { kind: 'permission' } }),
    sampleTerm('cell/t3', 'blocked', { project: 'sample-site', issue: 'S-0003' }, { report: { kind: 'question' } }),
    sampleTerm('cell/t4', 'blocked', { project: 'sample-site', issue: 'S-0004' }, { report: { kind: 'auth' } }),
    sampleTerm('cell/t5', 'blocked', { project: 'sample-site', issue: 'S-0005' })], machines: [{ name: 'cell' }], items: { 'sample-site': [] } };
  const { store, look } = await inboxCell(state);
  let m = await look();
  assert.deepEqual(plain(m.needs.map((i) => i.kind)).sort(), ['Auth', 'Permission', 'Question', null].sort());
  assert.deepEqual(lampOf(store), { ...LAMP0, light: 'amber', blocked: 4 });
  state.terms.push(sampleTerm('cell/t6', 'error', { project: 'sample-site', issue: 'S-0006' }));
  m = await look();
  assert.deepEqual(lampOf(store), { ...LAMP0, light: 'red', failed: 1, blocked: 4 });
  assert.equal(store['inbox.lantern'], 'red');
  state.terms.splice(1, 4);
  await look();
  assert.deepEqual(lampOf(store), { ...LAMP0, light: 'red', failed: 1 });
});

// オーナー待ちは Needs you の上の 1 行にプロジェクトごとの件数で出す（ADR-0043 決めたこと 7）
await check('inbox: merge 2 件・decision 1 件・task 1 件のプロジェクトは Needs you の上に件数の 1 行が出て琥珀。task だけなら行も灯りも無い。2 つのプロジェクトなら 2 行（ADR-0043 受け入れ条件 3・6）', async () => {
  const items = [wait('merge', 'S-0021', '2026-11-21T10:00:00Z'), wait('decision', 'S-0030', '2026-11-21T09:00:00Z'),
    wait('merge', 'S-0022', '2026-11-21T11:30:00Z'), wait('task', 'S-0031', '2026-11-20T08:00:00Z')];
  const state = { terms: [cos('cell/t1', 'sample-site')], machines: [{ name: 'cell' }], items: { 'sample-site': items } };
  const { store, look, draw } = await inboxCell(state);
  const m = await look();
  assert.equal(m.owed.length, 1);
  const tree = draw();
  const line = byId(tree, 'owed-cell/sample-site');
  assert.ok(line, '件数の行が無い');
  assert.deepEqual(plain(textOf(line)), ['sample-site', '2 to merge · 1 to decide', '3h'], '件数の行の中身（いちばん古い待ちは task を数えず 09:00）');
  assert.ok(colors(line).includes(AMBER), '件数の行に琥珀の印が無い');
  const all = textOf(tree);
  assert.ok(!all.includes('Nothing needs you.'), '「Nothing needs you.」が出た');
  // The line sits above Needs you, with no heading of its own.
  state.terms.push(sampleTerm('cell/t2', 'blocked', { project: 'sample-site', issue: 'S-0002' }));
  await look();
  const order = textOf(draw());
  assert.ok(order.indexOf('2 to merge · 1 to decide') < order.indexOf('Needs you'), '件数の行が Needs you の上にない');
  state.terms.pop();
  await look();
  assert.deepEqual(lampOf(store), { ...LAMP0, light: 'amber', merge: 2, decision: 1 });
  assert.equal(store['inbox.lantern'], 'amber');
  // Hand work alone: no line, unlit.
  const only = await inboxCell({ ...state, items: { 'sample-site': [items[3]] } });
  assert.equal((await only.look()).owed.length, 0, 'task だけで行が出た');
  assert.deepEqual(lampOf(only.store), LAMP0);
  assert.ok(textOf(only.draw()).includes('Nothing needs you.'));
  // Two projects: two lines, by name.
  const two = await inboxCell({ terms: [cos('cell/t1', 'sample-site'), cos('cell/t9', 'other-site')], machines: [{ name: 'cell' }],
    items: { 'sample-site': [items[0]], 'other-site': [items[1]] } });
  assert.deepEqual(plain((await two.look()).owed.map((w) => [w.project, w.merge, w.decision])), [['other-site', 0, 1], ['sample-site', 1, 0]]);
  assert.deepEqual(plain(textOf(byId(two.draw(), 'owed-cell/other-site')).slice(0, 2)), ['other-site', '1 to decide']);
  assert.deepEqual(lampOf(two.store), { ...LAMP0, light: 'amber', merge: 1, decision: 1 });
});

await check('inbox: 問いの番号の無い判断の行（question も ask も無く answerable が false）だけのプロジェクトは「to decide」に数えて琥珀（ADR-0057 受け入れ条件 6）', async () => {
  const state = { terms: [cos('cell/t1', 'sample-site')], machines: [{ name: 'cell' }], items: { 'sample-site': [UNASKED] } };
  const { store, look, draw } = await inboxCell(state);
  const m = await look();
  assert.equal(m.owed.length, 1, '件数の行が無い');
  assert.deepEqual(plain(textOf(byId(draw(), 'owed-cell/sample-site')).slice(0, 2)), ['sample-site', '1 to decide']);
  assert.deepEqual(lampOf(store), { ...LAMP0, light: 'amber', decision: 1 });
});

await check('inbox: 件数の行を押すとオーナー待ちのペインを開き、ペインが無ければそのプロジェクトの Chief of Staff へ行く。マシンを絞ると外の件数の行は消えて「ほかのマシンで待っている数」に足され、行燈は変わらない（ADR-0043 受け入れ条件 4・6）', async () => {
  const items = { 'sample-site': [wait('merge', 'S-0021', '2026-11-21T10:00:00Z'), wait('merge', 'S-0022', '2026-11-21T10:00:00Z')], 'other-site': [wait('decision', 'B-0001', '2026-11-21T11:00:00Z')] };
  const terms = [cos('cell/t1', 'sample-site'), cos('lab/t1', 'other-site')];
  const machines = [{ name: 'cell' }, { name: 'lab' }];
  const click = async (c) => { const tree = c.draw(); args(byId(tree, 'owed-cell/sample-site'), 'on_click').at(-1)[0]({}, c.cx); return c.calls.run; };
  // With the pane: show the panel, select the waiting block.
  const withPane = await inboxCell({ terms, machines, items }, { layoutTree: PANE_LAYOUT });
  await withPane.look();
  assert.deepEqual(await click(withPane), [['layout.show', { id: 'panel' }], ['layout.select', { stack: 'panel-body', child: 'waiting' }]]);
  // Without it: the project's Chief of Staff (paneless: peek; in a pane: focus).
  const without = await inboxCell({ terms, machines, items });
  await without.look();
  assert.deepEqual(await click(without), [['terminal.peek', { terminal: 'cell/t1' }]]);
  const paned = await inboxCell({ terms, machines, items, agents: [{ address: 'cell/t1', status: 'idle', program: sampleProgram, title: 'CoS', space_name: 'sample-site' }] });
  await paned.look();
  assert.deepEqual(await click(paned), [['agent.focus', { terminal: 'cell/t1' }]]);
  // Picking one machine.
  const before = lampOf(without.store);
  without.v.picked = ['cell'];
  const m = await without.look();
  assert.deepEqual(plain(m.owed.map((w) => w.project)), ['sample-site'], 'ほかのマシンの件数の行が残る');
  assert.equal(m.elsewhere, 1, 'ほかのマシンの待ちが数に足されない');
  assert.ok(textOf(without.draw()).includes('+1 waiting elsewhere'));
  assert.deepEqual(lampOf(without.store), before, 'マシンを絞ると行燈の値が変わった');
  // A filter doesn't hide a count line, nor change the lamp.
  without.v.picked = null;
  without.v.filter = 'nothing matches this';
  assert.equal((await without.look()).owed.length, 2, '検索で件数の行が消えた');
  assert.deepEqual(lampOf(without.store), before, '検索で行燈の値が変わった');
});

// オーナー待ちを読めないプロジェクトでは Reply で灯す（ADR-0043 決めたこと 9）
await check('inbox: andon waiting list が 3 回続けて読めない（失敗・JSON でない・version 2・project 違い）と、役の返事が Reply で Needs you に出て琥珀、理由の 1 行が出る。2 回までは前の出力、読めれば戻る。Chief of Staff の無いプロジェクトの Chief Engineer も Reply（ADR-0043 受け入れ条件 5・6）', async () => {
  const good = (a) => waitOut(a.at(-1), [wait('merge', 'S-0021', '2026-11-21T10:00:00Z')]);
  const bad = {
    'fails': () => ({ code: 1, stdout: '', stderr: 'andon waiting list: kanban が見つからない\nmore' }),
    'not JSON': () => ({ code: 0, stdout: 'usage: andon', stderr: '' }),
    'version 2': (a) => ({ code: 0, stdout: JSON.stringify({ version: 2, project: a.at(-1), items: [] }), stderr: '' }),
    'another project': () => waitOut('other-site', []),
    'throws': () => { throw new Error('spawn andon ENOENT'); },
  };
  for (const [name, fail] of Object.entries(bad)) {
    let answer = good;
    const state = { terms: [cos('cell/t1', 'sample-site', 'done')], machines: [{ name: 'cell' }] };
    const c = await inboxCell(state, { reply: (a) => answer(a) });
    let m = await c.look();
    assert.ok(m.projects.find((i) => i.address === 'cell/t1')?.unread, `${name}: 読めたのに未読の印でない`);
    answer = fail;
    for (let n = 1; n <= 2; n++) {
      c.clock.t += 31000;
      m = await c.tick();
      assert.equal(m.owed.length, 1, `${name}: ${n} 回目で前の出力を使わない`);
      assert.ok(!m.needs.length && m.lost.length === 0, `${name}: ${n} 回目で読めない扱いにした`);
    }
    c.clock.t += 31000;
    m = await c.tick();
    assert.deepEqual(plain(m.needs.map((i) => [i.address, i.kind])), [['cell/t1', 'Reply']], `${name}: 3 回目で Reply にならない`);
    assert.equal(m.owed.length, 0, `${name}: 読めないのに件数の行が残る`);
    assert.equal(lit(c.store), 'amber');
    assert.deepEqual(lampOf(c.store), { ...LAMP0, light: 'amber', reply: 1, unreadable: 1 }, `${name}: 行燈の内訳`);
    const why = textOf(byId(c.draw(), 'lost-cell/sample-site'));
    assert.equal(why.length, 1, `${name}: 理由が 1 行でない`);
    assert.match(why[0], /^sample-site: replies light the lantern \(.+\)$/);
    assert.ok(!why[0].includes('\n'));
    answer = good;
    c.clock.t += 31000;
    m = await c.tick();
    assert.ok(!m.needs.length && m.projects.find((i) => i.address === 'cell/t1').unread && m.lost.length === 0, `${name}: 読めたのに戻らない`);
    assert.deepEqual(lampOf(c.store), { ...LAMP0, light: 'amber', merge: 1, unread: 1 });
  }
  // Never read yet: lights by replies as before, with no reason line.
  const fresh = await inboxCell({ terms: [cos('cell/t1', 'sample-site', 'done')], machines: [{ name: 'cell' }] });
  assert.deepEqual(plain(fresh.v.model().needs.map((i) => i.kind)), ['Reply'], 'まだ読めていない間に Reply で灯らない');
  assert.equal(fresh.v.model().lost.length, 0);
  // A Chief Engineer whose project has no Chief of Staff here.
  const alone = await inboxCell({ terms: [cos('cell/t1', 'sample-site'), ce('cell/t2', 'other-site', 'done')], machines: [{ name: 'cell' }], items: { 'sample-site': [] } });
  const m = await alone.look();
  assert.deepEqual(plain(m.needs.map((i) => [i.address, i.kind])), [['cell/t2', 'Reply']]);
  assert.deepEqual(plain(m.lost.map((s) => s.project)), ['other-site']);
  assert.match(textOf(byId(alone.draw(), 'lost-cell/other-site'))[0], /no Chief of Staff/);
  assert.deepEqual(lampOf(alone.store), { ...LAMP0, light: 'amber', reply: 1, unreadable: 1 });
});

// mod inbox がセルで呼び、数える式を持たず（ADR-0043 決めたこと 8）、状態を決めるのは mod inbox の 1 か所（ADR-0043 決めたこと 10）
await check('inbox: exec で呼ぶのは andon waiting list --json --project <名前> だけ。名前が決めた形でなければ呼ばず、同じ組の Chief of Staff が 2 つでも 1 回、写しが 2 つでも 10 秒に 1 回で行燈は同じ。タイマーは 1 本（ADR-0043 受け入れ条件 7）', async () => {
  const state = { terms: [cos('cell/t1', 'sample-site'), cos('cell/t2', 'sample-site'), cos('cell/t3', 'Bad/../x'), cos('t4', 'sample-site')],
    machines: [{ name: 'cell' }], items: { 'sample-site': [wait('decision', 'S-0030', '2026-11-21T09:00:00Z')] } };
  const store = {}, calls = { exec: [], run: [] }, clock = { t: T0 };
  const one = await inboxCell(state, { store, calls, clock });
  const two = await inboxCell(state, { store, calls, clock });
  assert.deepEqual(one.timers.map(([ms]) => ms), [30000], 'タイマーが 1 本の 30 秒でない');
  await one.look();
  await two.look();
  await two.tick();
  const want = [['andon', ['waiting', 'list', '--json', '--project', 'sample-site'], { on: 'cell' }], ['andon', ['waiting', 'list', '--json', '--project', 'sample-site'], { on: null }]];
  assert.deepEqual(calls.exec, want, '呼び出しが決まった一覧でない（組ごとに 1 回、名前の形の違うものは呼ばない）');
  assert.equal(lit(one.store), 'amber');
  assert.deepEqual(one.store, two.store);
  // The comparison sees a call it should: past the window, a state change reads again.
  clock.t += 11000;
  state.terms[0].status = 'working';
  await one.look();
  await two.look();
  assert.equal(calls.exec.length, 3, '状態が変わって 10 秒過ぎても読み直さない（比べる式が何も見ていない）');
  assert.deepEqual(calls.exec.at(-1), want[0]);
  // Within the window, a change doesn't call again.
  clock.t += 2000;
  state.terms[0].status = 'done';
  await one.look();
  await two.look();
  assert.equal(calls.exec.length, 3, '10 秒の中で 2 回呼んだ');
  const src = await readFile(`${HOST}/inbox/main.js`, 'utf8');
  assert.deepEqual(plain(src.match(/(?<![.\w])exec\([^)]*/g)), ['exec("andon", ["waiting", "list", "--json", "--project", p.project], { on: p.machine === LOCAL ? null : p.machine, timeout: READ_TIMEOUT }'], 'main.js の exec の呼び出しが 1 つでない');
  assert.doesNotMatch(src, /\bfetch\(|WebSocket|writeTextFile|\bhc\(/);
  // The andon mod's lantern still reads only inbox.lantern.
  assert.match(await readFile(`${HOST}/andon/brand.js`, 'utf8'), /const LANTERN = "inbox\.lantern";/);
  const readme = await readFile(`${HOST}/inbox/README.md`, 'utf8');
  assert.match(readme, /\| `exec\("andon", \["waiting", "list", "--json", "--project", slug\], \{on, timeout: 15000\}\)` \|/, 'README の What it runs に andon waiting list の行が無い');
});

// 渡すプロジェクトの名前の形は kanban の名前の形に揃える（ADR-0043 決めたこと 13）
await check('inbox: 名前の形が違うラベル（空白・大文字・引用符・パス）では呼ばず、出力の version・project の変種は読めない扱い。返らない呼び出しは 60 秒で諦めて読み直し、形の違う控えでは落ちない', async () => {
  for (const label of [' sample-site', 'sample-site ', 'Sample-site', "'sample-site'", 'sample site', 'a/b', '../x', '-', '-x', '_x', 'sample_team']) {
    const c = await inboxCell({ terms: [cos('cell/t1', label)], machines: [{ name: 'cell' }] });
    await c.look();
    await c.tick();
    // 'sample_team' is shaped like a project's slug (schema/project.schema.json) and is called: the check sees a call it should.
    assert.equal(c.calls.exec.length, label === 'sample_team' ? 1 : 0, `「${label}」で呼んだか、呼ぶべきものを呼ばなかった`);
  }
  // An underscore in the slug: its merge reaches the count line and the lantern.
  const team = await inboxCell({ terms: [cos('cell/t1', 'sample_team')], machines: [{ name: 'cell' }], items: { sample_team: [wait('merge', 'S-0021', '2026-11-21T10:00:00Z')] } });
  assert.deepEqual(plain((await team.look()).owed.map((w) => [w.project, w.merge])), [['sample_team', 1]], 'sample_team の件数の行が無い');
  assert.deepEqual(plain(team.calls.exec), [['andon', ['waiting', 'list', '--json', '--project', 'sample_team'], { on: 'cell' }]]);
  assert.equal(lit(team.store), 'amber', 'sample_team のマージの依頼で琥珀にならない');
  // Each call carries a timeout, so the App stops one that never comes back.
  assert.deepEqual(plain(team.calls.timeouts), [15000], 'exec に timeout を渡していない');
  const { parseWaiting } = await load(`${HOST}/inbox`, { machines: () => [], setAgentOrder: () => {}, nextCommand: () => null, shared: () => null, setShared: () => {} });
  const out = (o) => ({ code: 0, stdout: JSON.stringify(o), stderr: '' });
  for (const [r, want] of [
    [out({ version: '1', project: 'sample-site', items: [] }), /version 1$/], [out({ project: 'sample-site', items: [] }), /version undefined/],
    [out({ version: 1, project: 'sample-site ', items: [] }), /answered for sample-site$/], [out({ version: 1, project: 'Sample-site', items: [] }), /answered for/],
    [out({ version: 1, project: 'sample-site', items: {} }), /no items/], [{ code: 0, stdout: '', stderr: '' }, /no JSON/],
    [{ code: 127, stdout: '', stderr: '\nsh: andon: not found\n' }, /exited 127: sh: andon: not found$/],
    // The cell's andon refuses the name, older or newer than the inbox (ADR-0053 decision 9); another exit 2 is a failure.
    [{ code: 2, stdout: '', stderr: 'andon: 知らないコマンド: waiting list。近いのは andon waiting\n' }, /^the cell's andon and these host parts are different versions: reinstall the host parts$/],
    [{ code: 2, stdout: '', stderr: 'andon: andon waiting は andon waiting list に名前が変わった（古い名前では動かない）。andon waiting list で打ち直す\n' }, /^the cell's andon and these host parts are different versions: reinstall the host parts$/],
    [{ code: 2, stdout: '', stderr: 'andon waiting list: 決まらない\n' }, /exited 2: andon waiting list: 決まらない$/]]) {
    const [items, why] = plain(parseWaiting(r, 'sample-site'));
    assert.equal(items, null, `読めない出力を読んだ: ${JSON.stringify(r)}`);
    assert.match(why, want);
  }
  assert.deepEqual(plain(parseWaiting(out({ version: 1, project: 'sample-site', items: [{ kind: 'merge', since: 'x', title: 't' }] }), 'sample-site')), [[{ kind: 'merge', since: 'x' }], null]);
  // A call that never comes back: after a minute, the timer calls again.
  let hang = true;
  const c = await inboxCell({ terms: [cos('cell/t1', 'sample-site')], machines: [{ name: 'cell' }] }, { reply: (a) => (hang ? new Promise(() => {}) : waitOut(a.at(-1), [])) });
  c.v.render(c.cx);
  c.forget();
  assert.equal(c.calls.exec.length, 1);
  c.clock.t += 31000; for (const [, fn] of c.timers) fn(c.cx);
  assert.equal(c.calls.exec.length, 1, '返っていない呼び出しの間に、同じ写しがもう一度呼んだ');
  hang = false;
  c.clock.t += 31000;
  assert.equal((await c.tick()).lost.length, 0);
  assert.equal(c.calls.exec.length, 2, '返らない呼び出しを諦めない');
  // A store of another shape (an older or broken value) doesn't break the model.
  const odd = await inboxCell({ terms: [cos('cell/t1', 'sample-site', 'done')], machines: [{ name: 'cell' }] }, { store: { 'inbox.waiting': { 'cell/sample-site': { at: 0, ok: { items: 'nope' } } } }, reply: () => new Promise(() => {}) });
  assert.deepEqual(plain(odd.v.model().needs.map((i) => i.kind)), ['Reply']);
});

await check('inbox: 「次へ」は Needs you の行を古い順に回り、無くなれば未読の印のある役の行を古い順に回る（ADR-0043 受け入れ条件 8）', async () => {
  const state = { terms: [cos('cell/t1', 'sample-site'), ce('cell/t2', 'sample-site'), sampleTerm('cell/t3', 'idle', { project: 'sample-site', issue: 'S-0003' })],
    machines: [{ name: 'cell' }], items: { 'sample-site': [] } };
  const c = await inboxCell(state);
  await c.look();
  // The Chief Engineer replies first, then the Chief of Staff, then an issue's agent blocks.
  state.terms[0].status = 'working'; state.terms[1].status = 'working'; await c.look();
  c.clock.t += 1000; state.terms[1].status = 'done'; await c.look();
  c.clock.t += 1000; state.terms[0].status = 'done'; await c.look();
  c.clock.t += 1000; state.terms[2].status = 'blocked'; await c.look();
  const m = c.v.model();
  assert.deepEqual(plain(m.queue.map((i) => i.address)), ['cell/t3', 'cell/t2', 'cell/t1'], '次へが回る順');
  c.v.next(m);
  assert.deepEqual(c.calls.run.at(-1), ['terminal.peek', { terminal: 'cell/t3' }]);
  state.focused = { terminal: 'cell/t3' };
  c.v.next(c.v.model());
  assert.deepEqual(c.calls.run.at(-1), ['terminal.peek', { terminal: 'cell/t2' }], 'Needs you が無くなったあと未読の役へ行かない');
});

const lampPuts = (c) => (c.calls.puts ?? []).filter(([k]) => k === 'inbox.lamp').map(([, v]) => v);
const oneCell = (extra = {}) => ({ terms: [cos('cell/t1', 'sample-site')], machines: [{ name: 'cell' }], items: { 'sample-site': [] }, ...extra });

// ADR-0045 決めたこと 5
await check('inbox.lamp: version と at、置き直しの決まり（ADR-0045 受け入れ条件 10 の 7 つの場合）', async () => {
  const state = oneCell();
  const c = await inboxCell(state);
  await c.look();
  assert.deepEqual([lampPuts(c).length, lampPuts(c)[0].version, lampPuts(c)[0].at], [1, 2, T0], 'version と at');
  // A change is put at once.
  c.clock.t += 1000;
  state.terms.push(sampleTerm('cell/t2', 'blocked', { project: 'sample-site', issue: 'S-0002' }));
  c.v.model();
  assert.deepEqual([lampPuts(c).length, lampPuts(c)[1].blocked, lampPuts(c)[1].at], [2, 1, T0 + 1000], 'すぐ置き直さない');
  // No change: not before 30 seconds, then only `at` moves.
  c.clock.t += 29999;
  c.v.model();
  assert.equal(lampPuts(c).length, 2, '30 秒たつ前に置いた');
  c.clock.t += 1;
  c.v.model();
  assert.equal(lampPuts(c).length, 3, '30 秒で置き直さない');
  assert.deepEqual(lampPuts(c)[2], { ...lampPuts(c)[1], at: T0 + 31000 }, 'at のほかが変わった');
  // Ahead of now (the clock went back), or no number: put again.
  for (const at of [c.clock.t + 1, undefined, String(c.clock.t)]) {
    c.store['inbox.lamp'] = { ...c.store['inbox.lamp'], at };
    const n = lampPuts(c).length;
    c.v.model();
    assert.deepEqual([lampPuts(c).length, c.store['inbox.lamp'].at], [n + 1, c.clock.t], `at ${at} を置き直さない`);
  }
  // The same fields in another order are the same value.
  c.store['inbox.lamp'] = Object.fromEntries(Object.entries(c.store['inbox.lamp']).reverse());
  let n = lampPuts(c).length;
  c.v.model();
  assert.equal(lampPuts(c).length, n, '項目の順だけの違いで置いた');
  // Another version's value, a field more or one less: not the same.
  for (const spoil of [(v) => { v.version = 1; }, (v) => { v.extra = 1; }, (v) => { delete v.unread; }]) {
    spoil(c.store['inbox.lamp']);
    n = lampPuts(c).length;
    c.v.model();
    assert.equal(lampPuts(c).length, n + 1, '形の違う値を置き直さない');
  }
  assert.equal(lit(c.store), 'amber', 'inbox.lantern の値が変わった');
  // What an older inbox put (no version, no at), and no object at all.
  for (const was of [{ ...LAMP0 }, null, 'amber']) {
    const old = await inboxCell(oneCell(), { store: { 'inbox.lamp': was } });
    old.v.model();
    assert.deepEqual(lampOf(old.store), LAMP0, `${JSON.stringify(was)} を置き直さない`);
  }
});

await check('inbox.lamp: andon waiting list の結果で、描画もタイマーも待たずに merge が変わる（ADR-0045 受け入れ条件 10）', async () => {
  const state = oneCell();
  let answer;
  const c = await inboxCell(state, { reply: () => new Promise((resolve) => { answer = resolve; }) });
  c.draw();
  assert.equal(lampOf(c.store).merge, 0);
  answer(waitOut('sample-site', [wait('merge', 'S-0001', '2026-11-21T09:00:00Z')]));
  await new Promise((resolve) => setImmediate(resolve));
  assert.deepEqual([lampOf(c.store).merge, lit(c.store)], [1, 'amber'], '結果のあと置かれていない');
});

await check('inbox.lamp: 写しが 2 つでも 30 秒に置くのは 1 回（ADR-0045 受け入れ条件 10）', async () => {
  const state = oneCell(), store = {}, clock = { t: T0 }, calls = { exec: [], run: [] };
  const a = await inboxCell(state, { store, clock, calls });
  const b = await inboxCell(state, { store, clock, calls });
  await a.look(); await b.look();
  for (let i = 1; i <= 4; i++) {
    clock.t = T0 + i * 30000;
    const n = lampPuts(a).length;
    await a.tick();
    clock.t += 200;
    await b.tick();
    assert.equal(lampPuts(a).length, n + 1, `${i} 回目: 2 つの写しが置いた`);
  }
});

// ADR-0045 決めたこと 14
await check('inbox → plugin: 本物の mod が置いた値を、本物の plugin が同じ色と合計で描く（ADR-0045 受け入れ条件 11）', async () => {
  const state = oneCell();
  state.terms.push(sampleTerm('cell/t2', 'error', { project: 'sample-site', issue: 'S-0002' }), sampleTerm('cell/t3', 'blocked', { project: 'sample-site', issue: 'S-0003' }));
  state.items['sample-site'] = [wait('merge', 'S-0004', '2026-11-21T09:00:00Z'), wait('merge', 'S-0005', '2026-11-21T09:30:00Z'), wait('decision', 'S-0006', '2026-11-21T10:00:00Z')];
  const c = await inboxCell(state);
  await c.look();
  const d = await deck({ at: c.clock.t });
  try {
    d.put(c.store);
    d.event('willAppear');
    const image = d.images()[0];
    assert.ok(svgOf(image).includes('#D8453B'), '赤でない');
    assert.deepEqual(textsOf(image), ['5', '1 failed', '1 blocked']);
    // The red is answered; a minute later only the ledger waits.
    state.terms.splice(1, 2);
    c.clock.t += 60000; d.clock = c.clock.t;
    await c.tick();
    d.put(c.store);
    d.tick(0);
    assert.ok(svgOf(d.images().at(-1)).includes('#F0A202'), '琥珀でない');
    assert.deepEqual(textsOf(d.images().at(-1)), ['3', '1 decide', '2 merge']);
  } finally { await d.done(); }
});

// ADR-0045 決めたこと 9
await check('inbox.call: Needs you の古い順 → 件数の行 → 先頭（ADR-0045 受け入れ条件 12 の 5 つの場合）', async () => {
  const PANE = [['layout.show', { id: 'panel' }], ['layout.select', { stack: 'panel-body', child: 'waiting' }]];
  const peek = (t) => [['terminal.peek', { terminal: `cell/${t}` }]];
  const calling = async (options = {}, items = { 'sample-site': [wait('merge', 'S-0009', '2026-11-21T01:00:00Z')] }) => {
    const state = oneCell({ items });
    state.terms.push(sampleTerm('cell/t2', 'idle', { project: 'sample-site', issue: 'S-0002' }), sampleTerm('cell/t3', 'idle', { project: 'sample-site', issue: 'S-0003' }));
    const c = await inboxCell(state, options);
    await c.look();
    c.clock.t += 1000; state.terms[2].status = 'blocked'; await c.look();
    c.clock.t += 1000; state.terms[1].status = 'blocked'; await c.look();
    const press = () => { const n = c.calls.run.length; c.v.command('call', c.cx); return c.calls.run.slice(n); };
    return { c, state, press };
  };
  const round = (press) => [press(), press(), press(), press()];

  const bare = await calling();
  assert.deepEqual(round(bare.press), [peek('t3'), peek('t2'), peek('t1'), peek('t3')], 'ペインの無いレイアウト');
  assert.deepEqual(round((await calling({ layoutTree: PANE_LAYOUT })).press), [peek('t3'), peek('t2'), PANE, peek('t3')], 'ペインのあるレイアウト');

  const narrowed = await calling();
  narrowed.c.v.picked = ['local'];
  assert.deepEqual(plain(narrowed.c.v.model().needs), [], '絞り込みが効いていない（検査が何も見ていない）');
  assert.deepEqual(round(narrowed.press), [peek('t3'), peek('t2'), peek('t1'), peek('t3')], 'マシンの絞り込みで順が変わった');
  narrowed.c.v.picked = null;
  narrowed.c.v.filter = 'no such row';
  assert.deepEqual(plain(narrowed.c.v.model().needs), [], '検索が効いていない（検査が何も見ていない）');
  assert.deepEqual(round(narrowed.press), [peek('t2'), peek('t1'), peek('t3'), peek('t2')], '検索で順が変わった');

  // What was opened last is gone: from the front.
  const gone = await calling();
  gone.press(); gone.press();
  gone.state.terms[1].status = 'working';
  assert.deepEqual(gone.press(), peek('t3'), '前に開いたものが無いのに先頭でない');

  // Two count lines go by their oldest wait, not by name.
  const two = oneCell({ items: { 'a-site': [wait('merge', 'S-0001', '2026-11-21T10:00:00Z')], 'b-site': [wait('decision', 'S-0002', '2026-11-21T08:00:00Z')] } });
  two.terms = [cos('cell/t1', 'a-site'), cos('cell/t2', 'b-site')];
  const t = await inboxCell(two);
  await t.look();
  t.v.command('call', t.cx); t.v.command('call', t.cx);
  assert.deepEqual(t.calls.run, [...peek('t2'), ...peek('t1')], '件数の行が古い順でない');

  const none = await inboxCell(oneCell());
  await none.look();
  none.v.command('call', none.cx);
  assert.deepEqual(none.calls.run, [], '空なのに何か開いた');

  // next still stays inside the pick and skips the one in view.
  const next = await calling();
  next.state.focused = { terminal: 'cell/t3' };
  next.c.v.command('next', next.c.cx);
  assert.deepEqual(next.c.calls.run, peek('t2'), 'inbox.next の動きが変わった');
});

await check('inbox の README に inbox.lamp の全項目の表と inbox.call がある（ADR-0045 受け入れ条件 13）', async () => {
  const c = await inboxCell(oneCell());
  await c.look();
  const names = Object.keys(c.store['inbox.lamp']);
  assert.equal(names.length, 12);
  const missing = (text) => [
    ...names.filter((name) => !new RegExp(`^\\| *\`${name}\` *\\|`, 'm').test(text)),
    ...(/`inbox\.call`/.test(text) ? [] : ['inbox.call']),
  ];
  const readme = await readFile(`${HOST}/inbox/README.md`, 'utf8');
  assert.deepEqual(missing(readme), []);
  for (const name of [...names, 'inbox.call']) {
    assert.deepEqual(missing(readme.replaceAll(`\`${name}\``, '`gone`')), [name], `${name} が無くても通る`);
  }
});

// Owner waits that call and those left for later (ADR-0062 decisions 7 and 8, acceptance 14 to 16).
const called = (kind, id, since, call, extra = {}) => ({ ...wait(kind, id, since), call, ...extra });
const CALLED = [
  called('merge', 'S-0041', '2026-11-21T10:00:00Z', true), called('decision', 'S-0042', '2026-11-21T09:00:00Z', true),
  called('task', 'S-0043', '2026-11-21T11:00:00Z', true),
  ...['S-0044', 'S-0045', 'S-0046'].map((id) => called('decision', id, '2026-11-19T08:00:00Z', false, { later: '急がない' })),
];

// ADR-0062 決めたこと 2・5・7
await check('inbox: call のある出力は call で数える。呼ぶ merge・decision・task が 1 件ずつと置いた decision 3 件で、件数の行は「1 to merge · 1 to decide · 1 to do」、琥珀、inbox.lamp は version 2・task 1・later 3。置いたものだけなら行も灯りも無い。call の無い出力は今までどおり（ADR-0062 受け入れ条件 14）', async () => {
  // 1. Calling and left for later together.
  const c = await inboxCell({ terms: [cos('cell/t1', 'sample-site')], machines: [{ name: 'cell' }], items: { 'sample-site': CALLED } });
  const m = await c.look();
  assert.deepEqual(plain(textOf(byId(c.draw(), 'owed-cell/sample-site'))), ['sample-site', '1 to merge · 1 to decide · 1 to do', '3h'],
    '件数の行の中身（いちばん古い待ちは置いたものを数えず 09:00）');
  assert.deepEqual(lampOf(c.store), { ...LAMP0, light: 'amber', merge: 1, decision: 1, task: 1, later: 3 });
  assert.equal(lit(c.store), 'amber');
  assert.equal(m.calls.length, 1, 'inbox.call が件数の行を回らない');
  // Hand work that calls lights alone.
  const task = await inboxCell({ terms: [cos('cell/t1', 'sample-site')], machines: [{ name: 'cell' }], items: { 'sample-site': [CALLED[2]] } });
  await task.look();
  assert.deepEqual(lampOf(task.store), { ...LAMP0, light: 'amber', task: 1 }, '呼ぶ手作業だけで灯らない');
  // 2. Only what is left for later, a task among it: no line, unlit, counted in later.
  const later = [...CALLED.slice(3), called('task', 'S-0047', '2026-11-20T08:00:00Z', false), called('merge', 'S-0048', '2026-11-20T08:00:00Z', false)];
  const left = await inboxCell({ terms: [cos('cell/t1', 'sample-site')], machines: [{ name: 'cell' }], items: { 'sample-site': later } });
  assert.equal((await left.look()).owed.length, 0, '置いたものだけで件数の行が出た');
  assert.deepEqual(lampOf(left.store), { ...LAMP0, later: 5 });
  assert.equal(lit(left.store), null, '置いたものだけで灯った');
  assert.ok(textOf(left.draw()).includes('Nothing needs you.'));
  // 3. Without call (an andon older than the field): merges and decisions, not tasks; nothing is later.
  const old = CALLED.map(({ call, later: _, ...x }) => x);
  const before = await inboxCell({ terms: [cos('cell/t1', 'sample-site')], machines: [{ name: 'cell' }], items: { 'sample-site': old } });
  await before.look();
  assert.deepEqual(lampOf(before.store), { ...LAMP0, light: 'amber', merge: 1, decision: 4 }, 'call の無い出力の数え方が変わった');
  assert.deepEqual(plain(textOf(byId(before.draw(), 'owed-cell/sample-site')).slice(0, 2)), ['sample-site', '1 to merge · 4 to decide']);
  // A call that isn't true or false is read as missing.
  const odd = await inboxCell({ terms: [cos('cell/t1', 'sample-site')], machines: [{ name: 'cell' }],
    items: { 'sample-site': [called('task', 'S-0049', '2026-11-21T08:00:00Z', 'true'), called('decision', 'S-0050', '2026-11-21T08:00:00Z', 'false')] } });
  await odd.look();
  assert.deepEqual(lampOf(odd.store), { ...LAMP0, light: 'amber', decision: 1 }, '真偽でない call を真偽として読んだ');
  // A kind the inbox doesn't know, even an inherited name, isn't counted.
  const unknown = await inboxCell({ terms: [cos('cell/t1', 'sample-site')], machines: [{ name: 'cell' }],
    items: { 'sample-site': [called('toString', 'S-0051', '2026-11-21T08:00:00Z', true), called('constructor', 'S-0052', '2026-11-21T08:00:00Z', false)] } });
  assert.equal((await unknown.look()).owed.length, 0, '知らない kind で件数の行が出た');
  assert.deepEqual(lampOf(unknown.store), LAMP0, '知らない kind を数えた');
});

await check('inbox: 置いたものの数は、ほかのマシンへ絞っても、ほかのマシンで待っている数に足さない（ADR-0062 決めたこと 7）', async () => {
  const c = await inboxCell({ terms: [cos('cell/t1', 'sample-site'), cos('lab/t1', 'other-site')], machines: [{ name: 'cell' }, { name: 'lab' }],
    items: { 'sample-site': [CALLED[0]], 'other-site': [CALLED[2], ...CALLED.slice(3)] } });
  c.v.picked = ['cell'];
  const m = await c.look();
  assert.equal(m.elsewhere, 1, 'ほかのマシンの数に置いたものが入った');
  assert.deepEqual(lampOf(c.store), { ...LAMP0, light: 'amber', merge: 1, task: 1, later: 3 }, '絞り込みで inbox.lamp が変わった');
});

const LATER_WAITING = {
  ...SAMPLE_WAITING,
  items: [SAMPLE_WAITING.items[0], { ...SAMPLE_WAITING.items[2], call: true },
    { ...SAMPLE_WAITING.items[1], call: false, later: '急がない。次のリリースで決めればよい\n2 行目は読まない', later_until: '2026-12-01' },
    { kind: 'task', id: 'S-0032', title: '鍵を作り直す', since: '2026-11-20T02:00:00Z', holds: [], call: false, later: '月末でよい' }].map((i, n) => (n === 0 ? { ...i, call: true } : i)),
};
const rowIds = (tree) => walk(tree).map((n) => last(n, 'id')).filter((id) => /^waiting-row-|^waiting-later-heading$|^waiting-none-calling$/.test(id ?? ''));

// 守る決定: ADR-0081 決めたこと 15
await check('waiting: ウィンドウが見えない間は、時計が進んでも andon waiting list を打たず、見えたら 1 回読み直す。inbox は見えない間も読む（ADR-0081 決めたこと 15）', async () => {
  const { calls, here, timers, tick, draw, cx } = await waitingPane(json(SAMPLE_WAITING));
  const reads = () => calls.exec.filter(([c, a]) => c === 'andon' && a[1] === 'list').length;
  assert.deepEqual(timers.map(([ms]) => ms), [10000], 'タイマーが 1 本の 10 秒でない');
  assert.equal(reads(), 1, '開いたときに 1 回読まない');
  // Shown: the clock reads (the checks below can fail).
  await tick();
  assert.equal(reads(), 2, '見えている間に時計が進んでも読まない');
  // Hidden: the clock moves, the screen may be drawn, and nothing is read.
  here.visible = false;
  for (let i = 0; i < 5; i++) await tick();
  draw(); await cx.settle();
  assert.equal(reads(), 2, `見えない間に ${reads() - 2} 回読んだ`);
  // Shown again: the first draw reads once, the next draw doesn't.
  here.visible = true;
  draw(); await cx.settle();
  assert.equal(reads(), 3, '見えたときに読み直さない');
  draw(); await cx.settle();
  assert.equal(reads(), 3, '見えたあとの描き直しでまた読んだ');
  // Shown again without a draw: the next tick reads, once.
  here.visible = false;
  await tick();
  here.visible = true;
  await tick();
  assert.equal(reads(), 4, '見えたあとの時計で 1 回読まない');
  draw(); await cx.settle();
  assert.equal(reads(), 4, '時計で読み直したあとの描き直しでまた読んだ');
  // An App without window().visible reads as before.
  here.visible = undefined;
  await tick();
  assert.equal(reads(), 5, 'visible の無い App で時計が読まない');
  // inbox keeps reading while hidden: the Stream Deck keys read the lamp it puts back every 30 s (ADR-0045 decisions 2 and 5).
  // Any mention of visible, however it is read (window().visible, w?.["visible"]), is caught.
  const hides = /visible/;
  assert.match(await readFile(`${HOST}/waiting/main.js`, 'utf8'), hides, '見えるかを読む形が waiting に無い（下の行が何も見ない）');
  assert.doesNotMatch(await readFile(`${HOST}/inbox/main.js`, 'utf8'), hides, 'inbox が見えるかを読む（見えない間の読みを止める）');
});

// ADR-0062 決めたこと 8
await check('waiting: call が偽の行を Later の見出しの下に描き、開くと理由と日付が出て、選択肢のある判断は同じに答えられる。call の無い出力では見出しを出さない（ADR-0062 受け入れ条件 15）', async () => {
  const { draw, cx, calls } = await waitingPane(json(LATER_WAITING));
  let tree = draw();
  assert.deepEqual(rowIds(tree), ['waiting-row-S-0021', 'waiting-row-S-0031', 'waiting-later-heading', 'waiting-row-S-0030-1', 'waiting-row-S-0032'], '呼んでいる行・見出し・置いた行の順でない');
  assert.deepEqual(textOf(byId(tree, 'waiting-later-heading')), ['Later', '2']);
  const click = clickOn(cx);
  click(byId(tree, 'waiting-head-S-0030-1'));
  tree = draw();
  assert.deepEqual(textOf(byId(tree, 'waiting-later-S-0030-1')), ['急がない。次のリリースで決めればよい (until 2026-12-01)'], '開いた行に理由と日付が無い');
  click(byId(tree, 'waiting-option-S-0030-1-0'));
  tree = draw();
  const button = byId(tree, 'waiting-answer-S-0030-1');
  assert.ok(button, '置いた判断に答えるボタンが無い');
  click(button);
  await cx.settle();
  assert.deepEqual(calls.exec.filter((c) => c[1][1] === 'answer').map((c) => c[1]), [['waiting', 'answer', 'S-0030#1', '--option', '1']]);
  click(byId(tree, 'waiting-head-S-0032'));
  assert.deepEqual(textOf(byId(draw(), 'waiting-later-S-0032')), ['月末でよい'], '日付の無い理由の形');
  // A row that calls says nothing of later.
  click(byId(tree, 'waiting-head-S-0031'));
  assert.ok(!byId(draw(), 'waiting-later-S-0031'), '呼んでいる行に置いた理由の欄が出た');
  // Only rows left for later: one line first, then the heading.
  const only = (await waitingPane(json({ ...LATER_WAITING, items: LATER_WAITING.items.slice(2) }))).draw();
  assert.deepEqual(rowIds(only), ['waiting-none-calling', 'waiting-later-heading', 'waiting-row-S-0030-1', 'waiting-row-S-0032']);
  // Without call: no heading, every row as before, in the output's order.
  const old = (await waitingPane(json({ ...LATER_WAITING, items: LATER_WAITING.items.map(({ call, later, later_until, ...i }) => i) }))).draw();
  assert.deepEqual(rowIds(old), ['waiting-row-S-0021', 'waiting-row-S-0031', 'waiting-row-S-0030-1', 'waiting-row-S-0032'], 'call の無い出力に見出しを出した');
});

// 守る決定: ADR-0081 決めたこと 15
await check('kanban-board: ウィンドウが見えない間は、時計が進んでも kanban を読まず、見えたら 1 回読み直す（ADR-0081 決めたこと 15）', async () => {
  const tmp = await mkdtemp(path.join(os.tmpdir(), 'kanban-hidden-'));
  try {
    const root = `${tmp}/projects/sample-site`;
    await mkdir(`${root}/kanban/issues/S-0001`, { recursive: true });
    await writeFile(`${root}/kanban/config.yaml`, 'version: 3\n');
    await writeFile(`${root}/kanban/issues/S-0001/issue.yaml`, 'title: One\nstatus: todo\n');
    const here = { visible: undefined };
    let reads = 0, listIssues = null, change = null;
    const fire = async () => { const c = change; change = null; assert.ok(c, 'フォルダを見張っていない'); c(); await new Promise((r) => setTimeout(r, 0)); await settle(); };
    const ns = await load(`${HOST}/kanban-board`, {
      window: () => ({ platform: 'linux', visible: here.visible }), theme: () => THEME, focused: () => null, panes: () => [],
      spaces: () => [{ active: true, folder: root }], agents: () => [], terminals: () => [], props: () => ({}),
      // The folder watch: fire() says something under kanban/ changed.
      watchFolder: () => new Promise((r) => { change = r; }),
      readTextFile: async () => { throw new Error('read without the fixed script'); },
      exec: async (cmd, a, opts = {}) => {
        if (cmd === 'andon') return { code: 2, stdout: '', stderr: 'andon: unknown command' };
        if (cmd === 'git') return { code: 128, stdout: '', stderr: 'not a git repository' };
        // One read of the ledger runs the fixed script that prints every issue.yaml.
        if (cmd === 'sh' && a[1] === listIssues && a[3] === root) reads++;
        const r = spawnSync(cmd, a, { cwd: opts.cwd, encoding: 'utf8' });
        return { code: r.status, stdout: r.stdout, stderr: r.stderr };
      },
    }, recordingUi());
    listIssues = ns.LIST_ISSUES;
    assert.ok(listIssues, '課題を読む固定の台本が無い');
    const pending = [], timers = [];
    const cx = { focus_handle: () => ({ focus() {}, is_focused: () => false }), notify() {}, stop_propagation() {},
      timer: { every: (ms, fn) => timers.push([ms, fn]), after: (ms, fn) => { setTimeout(fn, ms); } }, spawn: (fn) => { pending.push(fn(cx)); } };
    // Everything spawned runs to its end, but the folder watch, which waits for the next change.
    const settle = async () => {
      for (let i = 0; i < pending.length; i++) await Promise.race([pending[i], new Promise((r) => setTimeout(r, 50))]);
      assert.equal(b.reading, false, '読みが終わらない');
    };
    const b = new ns.default();
    b.init({}, cx);
    const poll = timers.find(([ms]) => ms === 10000)?.[1];
    assert.ok(poll, `10 秒のタイマーが無い: ${timers.map(([ms]) => ms)}`);
    const tick = async () => { for (const [, fn] of timers) fn(cx); await settle(); };
    const draw = async () => { b.render(cx); await settle(); };
    await draw();
    assert.equal(reads, 1, '開いたときに 1 回読まない');
    assert.ok(b.data?.tasks?.some((t) => t.id === 'S-0001'), '課題を読めていない');
    // Shown: the clock reads (the checks below can fail).
    await tick();
    assert.equal(reads, 2, '見えている間に時計が進んでも読まない');
    // Hidden: the clock moves, the board may be drawn, and nothing is read.
    here.visible = false;
    for (let i = 0; i < 5; i++) await tick();
    await draw();
    assert.equal(reads, 2, `見えない間に ${reads - 2} 回読んだ`);
    // Shown again: the first draw reads once, the next draw doesn't.
    here.visible = true;
    await draw();
    assert.equal(reads, 3, '見えたときに読み直さない');
    await draw();
    assert.equal(reads, 3, '見えたあとの描き直しでまた読んだ');
    // Shown again without a draw: the next tick reads, once.
    here.visible = false;
    await tick();
    here.visible = true;
    await tick();
    assert.equal(reads, 4, '見えたあとの時計で 1 回読まない');
    await draw();
    assert.equal(reads, 4, '時計で読み直したあとの描き直しでまた読んだ');
    // The folder watch: a change reads while shown (the check below can fail), not while hidden.
    await fire();
    assert.equal(reads, 5, '見えている間に kanban が変わっても読まない');
    here.visible = false;
    await fire();
    assert.equal(reads, 5, '見えない間に kanban が変わって読んだ');
    here.visible = true;
    await draw();
    assert.equal(reads, 6, '見えない間の変化のあと、見えたときに読み直さない');
  } finally {
    await rm(tmp, { recursive: true, force: true });
  }
});

// ADR-0062 決めたこと 8
await check('kanban-board: Flow は call が偽の行だけの課題を琥珀にせず「Later」の印にし、呼んでいる課題は琥珀のまま先に並べる。call の無い行は呼んでいると読む（ADR-0062 受け入れ条件 15）', async () => {
  const out = (items) => ({ code: 0, stdout: JSON.stringify({ version: 1, at: '2026-11-21T10:00:00Z', project: 'sample-site', slots: {}, items }), stderr: '' });
  const reading = async (items) => {
    const ns = await load(`${HOST}/kanban-board`, { window: () => ({ platform: 'linux' }), exec: async () => out(items) });
    return fromMod(await ns.readWaiting('/cell/projects/sample-site', null));
  };
  const item = (kind, id, call) => ({ kind, id, title: id, since: '2026-11-21T04:00:00Z', holds: [], ...(call === undefined ? {} : { call }) });
  assert.deepEqual(await reading([item('merge', 'S-0001', true), item('decision', 'S-0002', false), item('task', 'S-0003'), item('decision', 'S-0004', false), item('task', 'S-0004', true)]),
    new Map([['S-0001', 'merge'], ['S-0002', 'later'], ['S-0003', 'task'], ['S-0004', 'task']]), '印の読み方');
  // Drawn: the later mark isn't amber; the calling mark is.
  const ui = recordingUi();
  const ns = await load(`${HOST}/kanban-board`, { window: () => ({ platform: 'linux' }), theme: () => THEME,
    focused: () => null, panes: () => [], spaces: () => [], agents: () => [], terminals: () => [], props: () => ({}) }, ui);
  const b = new ns.default();
  b.init({}, { focus_handle: () => ({ focus() {}, is_focused: () => false }), timer: { every() {}, after() {} }, spawn: () => {} });
  b.where = { key: JSON.stringify([null, null]), cwd: null, on: null };
  const ledger = ledgerOf('sample-site');
  b.root = ledger.root; b.searched = true;
  b.data = { ledgers: [ledger], tasks: TEN, columns: ledger.columns, unreadable: [] };
  b.view = 'flow';
  b.waits = new Map([['sample-site/S-0008', 'later']]);
  let tree = b.flowView(THEME);
  const mark = byId(tree, 'wb-wait-sample-site/S-0008');
  assert.deepEqual(textOf(mark), ['Later'], '置いた印の名前');
  assert.ok(!colors(mark).includes(AMBER), '置いた印を琥珀にした');
  b.waits = new Map([['sample-site/S-0008', 'decision']]);
  tree = b.flowView(THEME);
  assert.ok(colors(byId(tree, 'wb-wait-sample-site/S-0008')).includes(AMBER), '呼んでいる印が琥珀でない');
  // Order: a later wait doesn't put its issue first; a calling one does.
  const top = (waits) => fromMod(ns.flowRows([ledger], TEN, waits).filter((r) => r.kind === 'task' && r.depth === 0).map((r) => r.task.id))[0];
  const plainTop = top(new Map());
  const other = TEN.find((x) => x.parent == null && x.id !== plainTop && x.status !== 'done');
  assert.ok(other, '見本に先頭でない根の課題が無い（検査が何も見ていない）');
  assert.equal(top(new Map([[other.key, 'decision']])), other.id, '呼んでいる課題が先に来ない');
  assert.equal(top(new Map([[other.key, 'later']])), plainTop, '置いた課題が先に来た');
});

// ADR-0062 決めたこと 7
await check('inbox → plugin: 本物の mod が置いたバージョン 2 の値で、呼んでいる手作業 1 件だけなら琥珀に「1」と「1 task」を描く。バージョン 1 の値には「?」を描く（ADR-0062 受け入れ条件 16）', async () => {
  const c = await inboxCell({ ...oneCell(), items: { 'sample-site': [CALLED[2], ...CALLED.slice(3)] } });
  await c.look();
  assert.deepEqual(lampOf(c.store), { ...LAMP0, light: 'amber', task: 1, later: 3 });
  const d = await deck({ at: c.clock.t });
  try {
    d.put(c.store);
    d.event('willAppear');
    const image = d.images().at(-1);
    assert.ok(svgOf(image).includes('#F0A202'), '琥珀でない');
    assert.deepEqual(textsOf(image), ['1', '1 task']);
    // What an inbox older than this plugin puts (version 1).
    const { task, later, ...older } = c.store['inbox.lamp'];
    d.put({ 'inbox.lamp': { ...older, version: 1, merge: 1 } });
    d.tick(0);
    assert.deepEqual(textsOf(d.images().at(-1)), ['?'], 'バージョン 1 の値に「?」を描かない');
  } finally { await d.done(); }
});

// Merges the owner has reserved (ADR-0068 decision 13, added 2026-12-05): andon gives them `call` false with `reserved`.
const RESERVED_AT = { at: '2026-11-21T05:00:00Z', waiting: 'order' };
const reservedRowIds = (tree) => walk(tree).map((n) => last(n, 'id'))
  .filter((id) => /^waiting-row-|^waiting-(later|reserved)-heading$|^waiting-none-calling$/.test(id ?? ''));

await check('waiting: call が偽の予約済みのマージの行は、Later でなく Reserved の見出しの下に描き、置いた理由の欄を出さない。call が真の予約済みの行（前の andon）は呼んでいる行に残る（ADR-0068 決めたこと 13）', async () => {
  const merge = SAMPLE_WAITING.items[0];
  const reserved = { ...merge, call: false, reserved: RESERVED_AT };
  const items = [{ ...SAMPLE_WAITING.items[2], call: true }, LATER_WAITING.items[2], reserved];
  const { v, draw } = await waitingPane(json({ ...SAMPLE_WAITING, items }));
  let tree = draw();
  assert.deepEqual(reservedRowIds(tree), ['waiting-row-S-0031', 'waiting-later-heading', 'waiting-row-S-0030-1', 'waiting-reserved-heading', 'waiting-row-S-0021'],
    '呼んでいる行・置いた行・予約済みの行の順でない');
  assert.deepEqual(textOf(byId(tree, 'waiting-later-heading')), ['Later', '1'], '予約済みの行を置いた行に数えた');
  assert.deepEqual(textOf(byId(tree, 'waiting-reserved-heading')), ['Reserved', '1']);
  v.toggle('S-0021');
  tree = draw();
  assert.ok(byId(tree, 'waiting-reserved-S-0021'), '開いた予約済みの行に予約の時刻が無い');
  assert.ok(!byId(tree, 'waiting-later-S-0021'), '予約済みの行に置いた理由の欄が出た');
  assert.ok(byId(tree, 'waiting-pr-S-0021'), '予約済みの行に PR のボタンが無い');
  // Only a reserved merge: nothing calls you, then its heading.
  const only = (await waitingPane(json({ ...SAMPLE_WAITING, items: [reserved] }))).draw();
  assert.deepEqual(reservedRowIds(only), ['waiting-none-calling', 'waiting-reserved-heading', 'waiting-row-S-0021']);
  // An andon from before the change still calls it: it stays with what calls you, marked Reserved.
  const before = (await waitingPane(json({ ...SAMPLE_WAITING, items: [{ ...reserved, call: true }] }))).draw();
  assert.deepEqual(reservedRowIds(before), ['waiting-row-S-0021'], '呼んでいる予約済みの行を呼んでいる行から外した');
  assert.ok(byId(before, 'waiting-reserved-mark-S-0021'), '呼んでいる予約済みの行に印が無い');
});

await check('kanban-board: call が偽の予約済みのマージは琥珀の Merge でなく「Reserved」の印にし、課題を先に並べない。同じ課題の呼んでいる待ちが勝ち、置いた待ちには勝つ（ADR-0068 決めたこと 13）', async () => {
  const out = (items) => ({ code: 0, stdout: JSON.stringify({ version: 1, at: '2026-11-21T10:00:00Z', project: 'sample-site', slots: {}, items }), stderr: '' });
  const reading = async (items) => {
    const ns = await load(`${HOST}/kanban-board`, { window: () => ({ platform: 'linux' }), exec: async () => out(items) });
    return fromMod(await ns.readWaiting('/cell/projects/sample-site', null));
  };
  const item = (kind, id, call, extra = {}) => ({ kind, id, title: id, since: '2026-11-21T04:00:00Z', holds: [], call, ...extra });
  const r = { reserved: RESERVED_AT };
  assert.deepEqual(await reading([item('merge', 'S-0001', false, r), item('merge', 'S-0002', true, r), item('merge', 'S-0003', false, r), item('decision', 'S-0003', true),
    item('decision', 'S-0004', false), item('merge', 'S-0004', false, r), item('merge', 'S-0005', false), item('decision', 'S-0006', false, r), item('reserved', 'S-0007', true)]),
  new Map([['S-0001', 'reserved'], ['S-0002', 'merge'], ['S-0003', 'decision'], ['S-0004', 'reserved'], ['S-0005', 'later'], ['S-0006', 'later']]), '印の読み方');
  const ui = recordingUi();
  const ns = await load(`${HOST}/kanban-board`, { window: () => ({ platform: 'linux' }), theme: () => THEME,
    focused: () => null, panes: () => [], spaces: () => [], agents: () => [], terminals: () => [], props: () => ({}) }, ui);
  const b = new ns.default();
  b.init({}, { focus_handle: () => ({ focus() {}, is_focused: () => false }), timer: { every() {}, after() {} }, spawn: () => {} });
  b.where = { key: JSON.stringify([null, null]), cwd: null, on: null };
  const ledger = ledgerOf('sample-site');
  b.root = ledger.root; b.searched = true;
  b.data = { ledgers: [ledger], tasks: TEN, columns: ledger.columns, unreadable: [] };
  b.view = 'flow';
  b.waits = new Map([['sample-site/S-0008', 'reserved']]);
  const mark = byId(b.flowView(THEME), 'wb-wait-sample-site/S-0008');
  assert.deepEqual(textOf(mark), ['Reserved'], '予約済みの印の名前');
  assert.ok(!colors(mark).includes(AMBER), '予約済みの印を琥珀にした');
  const top = (waits) => fromMod(ns.flowRows([ledger], TEN, waits).filter((x) => x.kind === 'task' && x.depth === 0).map((x) => x.task.id))[0];
  const plainTop = top(new Map());
  const other = TEN.find((x) => x.parent == null && x.id !== plainTop && x.status !== 'done');
  assert.ok(other, '見本に先頭でない根の課題が無い（検査が何も見ていない）');
  assert.equal(top(new Map([[other.key, 'merge']])), other.id, '呼んでいるマージの課題が先に来ない（予約済みを見る式が何も見ていない）');
  assert.equal(top(new Map([[other.key, 'reserved']])), plainTop, '予約済みの課題が先に来た');
});

await check('inbox: call が偽の予約済みのマージは、件数の行にも灯りにも inbox.lamp の merge にも later にも数えない。予約していない呼ぶマージと並べても、数えるのはそれだけ（ADR-0068 決めたこと 13）', async () => {
  const reserved = called('merge', 'S-0060', '2026-11-21T08:00:00Z', false, { reserved: RESERVED_AT });
  const only = await inboxCell({ ...oneCell(), items: { 'sample-site': [reserved] } });
  assert.equal((await only.look()).owed.length, 0, '予約済みのマージだけで件数の行が出た');
  assert.deepEqual(lampOf(only.store), LAMP0, '予約済みのマージを数えた');
  assert.equal(lit(only.store), null, '予約済みのマージだけで灯った');
  const both = await inboxCell({ ...oneCell(), items: { 'sample-site': [reserved, CALLED[0], CALLED[3]] } });
  await both.look();
  assert.deepEqual(lampOf(both.store), { ...LAMP0, light: 'amber', merge: 1, later: 1 }, '予約済みのマージを merge か later に数えた');
  assert.deepEqual(plain(textOf(byId(both.draw(), 'owed-cell/sample-site')).slice(0, 2)), ['sample-site', '1 to merge']);
  // The same merge from an andon that still calls it is counted as before.
  const before = await inboxCell({ ...oneCell(), items: { 'sample-site': [{ ...reserved, call: true }] } });
  await before.look();
  assert.deepEqual(lampOf(before.store), { ...LAMP0, light: 'amber', merge: 1 }, '呼ぶ予約済みのマージ（前の andon）を数えない');
});

if (failed) process.exit(1);

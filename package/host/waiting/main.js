// Waiting on you: what waits on the owner in the focused pane's project, for the right panel.
// The list is `andon waiting list --json` run in the cell (Andon's docs/contract.md §25): the command holds
// the counting rule, and the mod only draws its output in its order (ADR-0042 decisions 12 and 14). What the
// output leaves for later (`call` false) goes under a "Later" heading, answered the same way (ADR-0062 decision 8).
// A merge the owner has reserved (`call` false with `reserved`) doesn't call either and goes under a "Reserved"
// heading (ADR-0068 decision 13).
// Its one way to write is `andon waiting answer` on a decision the output marks answerable, run only when
// the person picks an option and then presses the answer button (decisions 17 and 18). The command checks
// the question and writes the answer; the mod holds no rule of what may be answered.
// Opened as an overlay (the palette, or the pane's header button), the same mod draws the sweep instead: every
// project's waits one at a time, answered with the keys (ADR-0081 decisions 3 to 8). A task's handoff text, from
// `andon task handoff`, goes to the clipboard unchanged (decision 9).

import { View, div, svg } from "gpui-kit";
import { v_flex, h_flex } from "gpui-base";
import { spaces, panes, focused, terminals, exec, run, theme, window, layout, nextCommand, props, closeOverlay } from "herdr";

const CHROME = "mods/workspace-chrome";
export const VERSION = 1;
const POLL_MS = 10000;
const TIMEOUT_MS = 15000;
const KIND = { merge: "Merge", decision: "Decide", task: "Do" };
// A question as the output names it (schema/waiting.schema.json): it starts with a letter or digit, so it is never a flag.
const QUESTION = /^[A-Za-z0-9][A-Za-z0-9._-]*#[1-9][0-9]*$/;
// The andon layout's right panel, which the inbox shows this block in (layout.show) and this pane hides.
export const PANEL = "panel";
// A project name the mod passes to andon, as the inbox checks it: the shape of a kanban project's slug.
const SLUG = /^[a-z0-9][a-z0-9_-]*$/;
// An issue id the mod passes to andon: it starts with a letter or digit, so it is never a flag.
const ISSUE = /^[A-Za-z0-9][A-Za-z0-9._-]*$/;
// How long "Copied" stays on the copy button.
const COPIED_MS = 2000;
// The sweep: after moving to a row, Enter and the digits wait this long (ADR-0081 decision 6). A test changes it.
export const SWEEP = { settleMs: 700 };

// Whether a layout tree has this mod inside the panel: only then can the pane close it.
function holds(node, under) {
  const here = under || node?.id === PANEL;
  return (here && node?.content?.mod === "waiting") || (Array.isArray(node?.children) && node.children.some((n) => holds(n, here)));
}
export const inPanel = () => holds(layout(), false);

// Where the person is: the focused pane's folder and machine, as Herdr's Files panel finds them.
function location() {
  const space = spaces().find((s) => s.active), f = focused();
  const pane = f?.pane ? panes().find((p) => p.pane === f.pane) : null;
  const on = f?.pane === null ? (f.terminal?.includes("/") ? f.terminal.split("/")[0] : null) : space?.machine ?? null;
  return { cwd: pane?.cwd || f?.cwd || space?.folder || null, on };
}

function duration(ms) {
  const m = Math.floor(ms / 60000);
  if (m < 1) return "<1m";
  if (m < 60) return `${m}m`;
  const h = Math.floor(m / 60);
  return h < 24 ? `${h}h` : `${Math.floor(h / 24)}d`;
}

const firstLine = (s) => String(s ?? "").trim().split("\n")[0].trim();

// Whether the output left the row for later. A row without `call` (an andon older than the field) calls.
// A reserved merge that doesn't call isn't left for later: it is reserved (isReserved).
export const isLater = (i) => i?.call === false && reservation(i) === null;
// Whether the row is a reserved merge that doesn't call (ADR-0068 decision 13). A reserved merge from an andon
// that still calls it (`call` true) stays with what calls you.
export const isReserved = (i) => i?.call === false && reservation(i) !== null;

// What a reserved merge waits for (the item's `reserved.waiting`, ADR-0068 decision 13). None: past the queue's wait limit.
const RESERVED_WAITS = {
  order: "waiting for an earlier PR",
  checks: "waiting for the checks and the gate",
  main: "waiting: the default branch's checks fail",
  conflict: "conflicts: it can't be updated",
};
// A merge the owner has reserved (GitHub auto-merge): the output's `reserved`, on merge rows only.
export function reservation(i) {
  const r = i?.kind === "merge" ? i.reserved : null;
  if (!r || typeof r !== "object" || typeof r.at !== "string") return null;
  return { at: r.at, waits: RESERVED_WAITS[r.waiting] ?? "waiting for the dispatcher to update or merge it" };
}

// andon's refusal of a name it doesn't have (an older andon: "知らない", a newer one: "名前が変わった"). The
// arguments are fixed, so the cell's andon and these host parts are from different versions, and reinstalling
// the parts puts the cell's copy here (ADR-0053 decision 9).
const MISMATCH = /知らない|名前が変わった/;
const VERSIONS_DIFFER = "This cell's andon and this pane are different versions: reinstall the host parts";

// What one run of the command gives: { data } to draw, or { reason } in one line.
export function readOutput(r) {
  if (!r) return { reason: "andon waiting list did not run" };
  // 127: the shell found no such command (a cell without andon).
  if (r.code === 127) return { reason: "This cell has no andon: update the cell's Andon" };
  if (r.code === 2 && MISMATCH.test(String(r.stderr ?? ""))) return { reason: VERSIONS_DIFFER };
  if (r.code !== 0) return { reason: `andon waiting list failed: ${firstLine(r.stderr) || `exit ${r.code}`}` };
  let data;
  try { data = JSON.parse(r.stdout); } catch { return { reason: "andon waiting list printed something that is not JSON" }; }
  if (!data || typeof data !== "object") return { reason: "andon waiting list printed something that is not JSON" };
  if (data.version !== VERSION) return { reason: `andon waiting list speaks version ${data.version}; this pane reads version ${VERSION}` };
  if (!data.slots || !Array.isArray(data.items)) return { reason: "andon waiting list printed no slots or items" };
  return { data };
}

// What one run of `andon waiting answer` gives: null when it wrote, else the reason in one line.
export function answerFailure(r) {
  if (!r) return "andon waiting answer did not run";
  if (r.code === 0) return null;
  if (r.code === 127) return "This cell has no andon: update the cell's Andon";
  if (r.code === 2 && MISMATCH.test(String(r.stderr ?? ""))) return VERSIONS_DIFFER;
  return `Not answered: ${firstLine(r.stderr) || `exit ${r.code}`}`;
}

// A call the App doesn't end in time (the mod waits a little past the command's own timeout): the same as no run.
const HUNG = Symbol("hung");
const CALL_LIMIT_MS = TIMEOUT_MS + 5000;
function within(timer, call) {
  return Promise.race([call, new Promise((resolve) => timer?.after?.(CALL_LIMIT_MS, () => resolve(HUNG)))]);
}

// What one run of `andon task handoff` gives: { text } to put on the clipboard as it is, or { reason } in one line.
// A cell whose andon has no such leaf refuses the name (exit 2): nothing goes to the clipboard.
export function handoffOutput(r) {
  if (!r) return { reason: "andon task handoff did not run" };
  if (r.code === 127) return { reason: "This cell has no andon: update the cell's Andon" };
  if (r.code === 2 && MISMATCH.test(String(r.stderr ?? ""))) return { reason: "This cell's andon has no andon task handoff: update the cell's Andon" };
  if (r.code !== 0) return { reason: `Not copied: ${firstLine(r.stderr) || `exit ${r.code}`}` };
  if (!String(r.stdout ?? "").trim()) return { reason: "Not copied: andon task handoff printed nothing" };
  return { text: String(r.stdout) };
}

// Runs `andon task handoff <id> --project <slug>` on the machine the row was read on: { text } or { reason }.
async function runHandoff(timer, id, project, where) {
  if (!ISSUE.test(String(id ?? "")) || !SLUG.test(String(project ?? ""))) return { reason: "Not copied: the row has no issue or project andon takes" };
  try {
    // The command and its arguments are fixed: the id and the project come from the output, checked above.
    const r = await within(timer, exec("andon", ["task", "handoff", id, "--project", project], { cwd: where.cwd ?? undefined, on: where.on, timeout: TIMEOUT_MS }));
    return r === HUNG ? { reason: "Not copied: andon task handoff did not answer in time" } : handoffOutput(r);
  } catch (e) {
    return { reason: `Can't run andon task handoff: ${firstLine(e?.message ?? e)}` };
  }
}

// Writes the handoff text, unless the clipboard changed since the press (you copied something else meanwhile).
// Null when written, else the reason in one line.
function putHandoff(cx, got, before) {
  if (got.reason) return got.reason;
  if (cx.read_from_clipboard?.() !== before) return "Not copied: the clipboard changed while andon task handoff ran";
  cx.write_to_clipboard(got.text);
  return null;
}

// A web link: http(s) only, anything else could name a program.
const WEB = /^https?:\/\/[^\s]+$/i;

// Web links open in the person's browser. Null when it opened (or the link isn't a web link), else why not,
// in one line, for the row to show. As files-plus's openWith: a program that doesn't start or that fails says
// why; explorer.exe exits 1 even when it opened the link, so 1 with nothing on stderr is taken as opened.
async function openWeb(url) {
  if (!WEB.test(url)) return null;
  const platform = window()?.platform;
  const program = platform === "windows" ? "explorer.exe" : platform === "macos" ? "open" : "xdg-open";
  let r;
  try { r = await exec(platform === "windows" ? "explorer.exe" : platform === "macos" ? "open" : "xdg-open", [url]); }
  catch (e) { return `Not opened: can't start ${program}: ${firstLine(e?.message ?? e)}`; }
  const said = firstLine(r?.stderr);
  if (r?.code === 0 || (program === "explorer.exe" && r?.code === 1 && !said)) return null;
  return `Not opened: ${said || `${program} failed (exit ${r?.code ?? "unknown"})`}`;
}

export default class Waiting extends View {
  init(_props, cx) {
    this.handle = cx.focus_handle();
    this.timer = cx.timer;
    // Opened as an overlay: the sweep, read once now and after each answer, never on a timer (decision 8).
    this.overlay = props()?.overlay ?? null;
    if (this.overlay) {
      this.initSweep(cx);
      return;
    }
    this.where = null;
    this.data = null;
    this.reason = null;
    this.reading = false;
    this.open = new Set();
    this.forget();
    this.refresh(cx);
    cx.timer.every(POLL_MS, (cx) => this.poll(cx));
    // pane.go hands the keyboard over with "focus" (mod.json: focusable).
    cx.spawn(async (cx) => {
      for (;;) {
        const c = await nextCommand();
        if (c === "focus" || c === "waiting.focus") this.handle.focus();
        cx.notify();
      }
    });
  }

  // Hides the right panel. The copy stays alive while hidden, so what was read, the open rows, the picks and an
  // answer in flight are there when the inbox shows the panel again. Holding the keyboard, it is first handed to
  // the left, as the inbox's Esc hands it to the right, so it doesn't stay on a hidden pane.
  // Not close(): Herdr calls a View's close(cx) as its cleanup when the block goes and on quit.
  closePanel() {
    if (!inPanel()) return false;
    if (this.handle.is_focused()) run("pane.go", { direction: "left" });
    run("layout.hide", { id: PANEL });
    return true;
  }

  // Keys while the pane holds the keyboard: Esc closes the panel. (key(i) is a row's key.)
  onKey(e, cx) {
    if (e.modifiers?.control || e.modifiers?.alt || e.modifiers?.platform) return;
    if (e.key !== "escape" || !this.closePanel()) return;
    cx.stop_propagation();
    cx.notify();
  }

  // Where the rows are read from: the focused pane's place, except while this pane holds the keyboard. Then the
  // focused pane may be reported otherwise (clicking a row takes the keyboard), and the place stays as it was.
  place() {
    if (this.where && this.handle.is_focused()) return { cwd: this.where.cwd, on: this.where.on };
    return location();
  }

  // The timer's read. While the window is hidden nobody sees the pane: skip it, and read once when it shows.
  poll(cx) {
    if (window()?.visible === false) { this.missed = true; return; }
    this.missed = false;
    this.refresh(cx);
  }

  // Runs the command in the focused pane's folder on its machine; a new place drops what was read.
  refresh(cx) {
    const { cwd, on } = this.place();
    const key = JSON.stringify([cwd, on]);
    if (this.where?.key !== key) {
      this.where = { key, cwd, on };
      this.data = null;
      this.reason = null;
      this.open = new Set();
      this.forget();
    }
    if (!cwd || this.reading) return;
    const where = this.where;
    this.reading = true;
    cx.spawn(async (cx) => {
      let got;
      try {
        // The command and its arguments are fixed: no path and no slug from the screen goes into them.
        got = readOutput(await exec("andon", ["waiting", "list", "--json"], { cwd, on, timeout: TIMEOUT_MS }));
      } catch (e) {
        got = { reason: `Can't run andon waiting list: ${firstLine(e?.message ?? e)}` };
      } finally {
        this.reading = false;
      }
      // The place changed while reading: read the new one now, not at the next tick.
      if (this.where !== where) { this.refresh(cx); return; }
      this.data = got.data ?? null;
      this.reason = got.reason ?? null;
      // An answered question leaves the list at the next read; until then its row stays answered.
      const listed = new Set((this.data?.items ?? []).map((i) => i.question));
      for (const q of this.answered.keys()) if (!listed.has(q)) this.answered.delete(q);
      cx.notify();
    });
  }

  // What the person did on the rows of one place: the picked option, answers in flight, answered, failed.
  forget() {
    this.picked = new Map();
    this.answering = new Set();
    this.answered = new Map();
    this.failed = new Map();
    this.copied = new Set();
    this.copyFailed = new Map();
    this.openFailed = new Map();
  }

  // The copy button on a task row: the handoff text of its issue, from the row's project on its machine.
  copy(i, cx) {
    const k = this.key(i), where = this.where, project = this.data?.project;
    if (!this.current(i) || i.kind !== "task" || !where?.cwd) return;
    this.copyFailed.delete(k);
    const before = cx.read_from_clipboard?.();
    cx.spawn(async (cx) => {
      const got = await runHandoff(this.timer, i.id, project, where);
      // The place changed meanwhile (even before the pane read it): nothing is written.
      const here = this.place();
      if (this.where !== where || where.key !== JSON.stringify([here.cwd, here.on])) return;
      const reason = putHandoff(cx, got, before);
      if (reason) this.copyFailed.set(k, reason);
      else {
        this.copied.add(k);
        this.timer?.after(COPIED_MS, (cx) => { this.copied.delete(k); cx.notify(); });
      }
      cx.notify();
    });
  }

  // A row's key for its element ids and for opening it: a decision by its question (an issue can have two),
  // a merge or a task by its issue (one each).
  key(i) {
    return i.kind === "decision" && QUESTION.test(String(i.question ?? "")) ? i.question.replace("#", "-") : i.id;
  }

  // Whether the row is in what is on screen now, read from where the focus is now: a row drawn from a place
  // the focus has since left is not, even before the pane reads the new place.
  current(i) {
    const { cwd, on } = this.place();
    return this.where?.key === JSON.stringify([cwd, on]) && Array.isArray(this.data?.items) && this.data.items.includes(i);
  }

  // Whether this row takes an answer here: the output says so, and the question and its options are there.
  answerable(i) {
    return i.kind === "decision" && i.answerable === true && QUESTION.test(String(i.question ?? ""))
      && Array.isArray(i.ask?.options) && i.ask.options.length > 0 && !this.answered.has(i.question);
  }

  // The answer button: `andon waiting answer <id>#<n> --option <n>` in the folder and machine the row was read from.
  answer(i, n, cx) {
    const q = i.question, label = i.ask?.options?.[n]?.label, where = this.where;
    if (!this.current(i) || !this.answerable(i) || !label || !where?.cwd || this.answering.has(q)) return;
    this.answering.add(q);
    this.failed.delete(q);
    cx.notify();
    cx.spawn(async (cx) => {
      let reason;
      try {
        // The command and its arguments are fixed: the question comes from the output, the option is a number.
        reason = answerFailure(await exec("andon", ["waiting", "answer", q, "--option", String(n + 1)], { cwd: where.cwd, on: where.on, timeout: TIMEOUT_MS }));
      } catch (e) {
        reason = `Can't run andon waiting answer: ${firstLine(e?.message ?? e)}`;
      } finally {
        this.answering.delete(q);
      }
      // The place changed while answering: what was done there is dropped with it.
      if (this.where !== where) return;
      if (reason) this.failed.set(q, reason);
      else { this.answered.set(q, label); this.picked.delete(q); }
      cx.notify();
    });
  }

  // The project's Chief of Staff, as Herdr lists it: labels role and project, on the ledger's machine.
  chiefOfStaff(project) {
    const on = this.where?.on;
    return terminals().find((k) => k.state === "live" && k.labels?.role === "chief-of-staff" && k.labels?.project === project
      && (on ? k.address.startsWith(`${on}/`) : !k.address.includes("/"))) ?? null;
  }

  toggle(id) {
    if (this.open.has(id)) this.open.delete(id);
    else this.open.add(id);
  }

  slotsLine(t, s) {
    const text = `Slots ${s.working}/${s.limit} working · ${s.waiting} waiting on you`;
    return div().id("waiting-slots").px(16).h(26).flex_none().flex().items_center().text_size(11.5)
      .text_color(t.muted).child(text);
  }

  // A row's web link, opened in the browser: why it didn't open shows on the row (k) until the next try.
  // The rows of another place (forget) or another sweep have their own map, so a late answer lands nowhere;
  // only the row's last try may show its reason (a slow one that fails after a later one opened doesn't).
  openLink(k, url, cx) {
    const failed = this.openFailed, ask = {};
    (this.openAsks ??= new WeakMap()).set(failed, { ...this.openAsks.get(failed), [k]: ask });
    failed.delete(k);
    cx.spawn(async (cx) => {
      const reason = await openWeb(url);
      if (reason && this.openAsks.get(failed)?.[k] === ask) failed.set(k, reason);
      cx.notify();
    });
  }

  link(t, id, text, act) {
    return div().id(id).px(8).h(22).flex_none().flex().items_center().rounded(6).bg(t.raised).text_size(11.5).text_color(t.foreground)
      .cursor_pointer().hover((s) => s.bg(t.hover))
      .on_click((_e, cx) => { cx.stop_propagation(); act(cx); })
      .child(text);
  }

  // What an opened row shows: the question, facts, reason and options, what waits behind, and the ways out.
  detail(t, i, chief) {
    const ask = i.ask, k = this.key(i);
    const label = (text) => div().text_size(10.5).font_medium().text_color(t.dim).child(text);
    const line = (text, color = t.foreground) => div().text_size(12).text_color(color).child(String(text));
    const parts = [];
    if (ask) {
      parts.push(div().id(`waiting-question-${k}`).text_size(12.5).text_color(t.foreground).child(String(ask.question)));
      if (ask.facts?.length) parts.push(label("Facts"), ...ask.facts.map((f) => line(`· ${f}`, t.muted)));
      if (ask.reason) parts.push(label("Why"), line(ask.reason, t.muted));
      const can = this.answerable(i), picked = this.picked.get(i.question);
      parts.push(label("Options"), ...ask.options.map((o, n) => div().id(`waiting-option-${k}-${n}`).text_size(12)
        .text_color(o.pick || picked === n ? t.foreground : t.muted)
        .when(can, (el) => el.px(6).py(2).rounded(6).cursor_pointer().hover((s) => s.bg(t.hover))
          .when(picked === n, (el) => el.bg(t.raised))
          // Picking only marks the option: nothing is written until the answer button.
          .on_click((_e, cx) => {
            cx.stop_propagation();
            if (!this.current(i)) return;
            this.picked.set(i.question, n);
            this.failed.delete(i.question);
            cx.notify();
          }))
        .child(`${n + 1}. ${o.label}${o.pick ? " (recommended)" : ""}`)));
    } else if (i.reason) parts.push(line(i.reason, t.muted));
    // A task: the brief's text as the steps, line by line, and the brief's web links, each opening in the browser.
    if (i.kind === "task") {
      const steps = typeof i.steps === "string" ? i.steps.trim() : "";
      if (steps) parts.push(label("Steps"), v_flex().id(`waiting-steps-${k}`).gap(2)
        .children(steps.split("\n").map((l) => line(l.trim() ? l : " "))));
      const links = (Array.isArray(i.links) ? i.links : []).filter((u) => typeof u === "string" && WEB.test(u));
      if (links.length) parts.push(label("Links"), ...links.map((u, n) => div().id(`waiting-link-${k}-${n}`).text_size(12)
        .text_color(t.accent).px(6).py(2).rounded(6).cursor_pointer().hover((s) => s.bg(t.hover))
        .on_click((_e, cx) => { cx.stop_propagation(); this.openLink(k, u, cx); })
        .child(u)));
    }
    // Left for later: why, and the day it calls again when there is one (ADR-0062 decision 8).
    if (isLater(i)) {
      const why = firstLine(i.later), until = typeof i.later_until === "string" ? i.later_until : "";
      parts.push(label("Later"), div().id(`waiting-later-${k}`).text_size(12).text_color(t.muted)
        .child(`${why || "Left for later"}${until ? ` (until ${until})` : ""}`));
    }
    // Reserved: the merge is in the dispatcher's queue, not waiting on you; when and what for.
    const reserved = reservation(i);
    if (reserved) parts.push(label("Reserved"), div().id(`waiting-reserved-${k}`).text_size(12).text_color(t.muted)
      .child(`Since ${reserved.at}: ${reserved.waits}`));
    if (i.question) parts.push(line(`Question ${i.question}`, t.dim));
    // A merge is merged on GitHub. A decision the output doesn't mark answerable (no options, or irreversible),
    // and any answer that isn't one of the options, goes to the Chief of Staff.
    const answered = i.question ? this.answered.get(i.question) : undefined;
    const failed = i.question ? this.failed.get(i.question) : undefined;
    if (answered !== undefined) parts.push(div().id(`waiting-answered-note-${k}`).text_size(12).text_color(t.foreground).child(`Answered: ${answered}`));
    else if (this.answerable(i)) parts.push(line("Pick an option, then answer. Anything else, tell the Chief of Staff.", t.dim));
    else if (i.kind === "decision") parts.push(line("Answer it to the Chief of Staff.", t.dim));
    if (failed) parts.push(div().id(`waiting-answer-failed-${k}`).text_size(12).text_color(t.blocked).child(failed));
    const copyFailed = this.copyFailed.get(k);
    if (copyFailed) parts.push(div().id(`waiting-handoff-failed-${k}`).text_size(12).text_color(t.blocked).child(copyFailed));
    const openFailed = this.openFailed.get(k);
    if (openFailed) parts.push(div().id(`waiting-open-failed-${k}`).text_size(12).text_color(t.blocked).child(openFailed));
    if (i.holds?.length) parts.push(label("Waiting behind it"), line(i.holds.join(", "), t.muted));
    const ways = [];
    const picked = this.answerable(i) ? this.picked.get(i.question) : undefined;
    if (picked !== undefined && i.ask.options[picked]) {
      const busy = this.answering.has(i.question);
      ways.push(this.link(t, `waiting-answer-${k}`, busy ? "Answering…" : `Answer "${i.ask.options[picked].label}"`,
        (cx) => this.answer(i, picked, cx)));
    }
    if (i.kind === "merge" && i.pr) ways.push(this.link(t, `waiting-pr-${k}`, "Open PR", (cx) => this.openLink(k, i.pr, cx)));
    // A task: its handoff text for your own Claude Code, to the clipboard (ADR-0081 decision 9).
    if (i.kind === "task") ways.push(this.link(t, `waiting-handoff-${k}`, this.copied.has(k) ? "Copied" : "Copy for Claude Code", (cx) => this.copy(i, cx)));
    if (chief) ways.push(this.link(t, `waiting-cos-${k}`, "Go to Chief of Staff", () => run("agent.focus", { terminal: chief.address })));
    return v_flex().id(`waiting-detail-${k}`).pl(24).pr(4).pt(4).pb(6).gap(4).children(parts)
      .when(ways.length > 0, (el) => el.child(h_flex().pt(4).gap(6).children(ways)));
  }

  row(t, i, now, chief) {
    const k = this.key(i);
    const opened = this.open.has(k);
    const since = Date.parse(i.since);
    const held = i.holds?.length ?? 0;
    const answered = i.question ? this.answered.get(i.question) : undefined;
    const reserved = reservation(i) !== null;
    return v_flex().id(`waiting-row-${k}`).flex_none().rounded(8).when(opened, (el) => el.bg(t.selected))
      .child(h_flex().id(`waiting-head-${k}`).px(8).py(6).gap(8).items_center().rounded(8).cursor_pointer()
        .hover((s) => s.bg(t.hover))
        .on_click((_e, cx) => { this.toggle(k); cx.notify(); })
        .child(svg(`${CHROME}/chevron-${opened ? "down" : "right"}.svg`).size(11).flex_none().text_color(t.dim))
        .child(div().id(`waiting-kind-${k}`).flex_none().px(6).h(18).flex().items_center().rounded(5).bg(t.raised)
          .text_size(10.5).font_semibold().text_color(t.foreground).child(KIND[i.kind] ?? String(i.kind)))
        .child(v_flex().flex_1().min_w(0)
          .child(div().truncate().text_size(12.5).text_color(t.foreground).child(`${i.id} ${i.title ?? ""}`))
          .child(h_flex().gap(6).text_size(11).text_color(t.dim)
            .child(div().flex_none().child(Number.isNaN(since) ? "" : duration(now - since)))
            .when(held > 0, (el) => el.child(div().flex_none().child(`· ${held} waiting behind`)))
            .when(reserved, (el) => el.child(div().id(`waiting-reserved-mark-${k}`).flex_none().text_color(t.foreground).child("· Reserved")))
            .when(answered !== undefined, (el) => el.child(div().id(`waiting-answered-${k}`).flex_none().text_color(t.foreground)
              .child(`· Answered: ${answered}`))))))
      .when(opened, (el) => el.child(this.detail(t, i, chief)));
  }

  // ---- The sweep (ADR-0081 decisions 3 to 8): the overlay copy of this mod. ----

  // Where to read: one machine and project pair per live Chief of Staff terminal, as the inbox reads them,
  // in the inbox's Projects order (by project, then machine).
  sweepPairs() {
    const pairs = new Map();
    for (const k of terminals()) {
      const project = k.labels?.project;
      if (k.state !== "live" || k.labels?.role !== "chief-of-staff" || !project) continue;
      const on = k.address.includes("/") ? k.address.split("/")[0] : null;
      const key = `${on ?? ""}/${project}`;
      if (!pairs.has(key)) pairs.set(key, { key, on, project, cos: k.address });
    }
    // The inbox names this machine "local" when it orders machines.
    const machine = (p) => p.on ?? "local";
    return [...pairs.values()].sort((x, y) => x.project.localeCompare(y.project) || machine(x).localeCompare(machine(y)));
  }

  initSweep(cx) {
    this.pairs = this.sweepPairs();
    this.reads = new Map();   // pair key -> { data } or { reason }: the pair's latest read
    this.readNo = new Map();  // pair key -> the number of the newest read sent
    this.rows = null;         // fixed once every pair was read: { pair, item, key }
    this.at = 0;              // the row in view; rows.length is the end
    this.arrived = Date.now();
    this.picked = new Map();
    this.answering = new Set();
    this.answered = new Map(); // row key -> the option's label, answered here
    this.failed = new Map();
    this.skipped = new Set();
    this.copied = new Set();
    this.copyFailed = new Map();
    this.openFailed = new Map(); // row key -> why its link didn't open
    // A dialog takes the keyboard when it opens (focus can't move during a render).
    cx.timer.after(30, () => this.handle.focus());
    for (const p of this.pairs) if (SLUG.test(p.project)) this.readPair(p, cx);
    this.buildRows();
  }

  // One read of a pair: `andon waiting list --json --project <slug>` on its machine.
  readPair(p, cx) {
    // Only the newest read of a pair counts: one that comes back after a later one is dropped.
    const n = (this.readNo.get(p.key) ?? 0) + 1;
    this.readNo.set(p.key, n);
    cx.spawn(async (cx) => {
      let got;
      try {
        // The command and its arguments are fixed: the project is a Chief of Staff's label, checked against SLUG.
        const r = await within(this.timer, exec("andon", ["waiting", "list", "--json", "--project", p.project], { on: p.on, timeout: TIMEOUT_MS }));
        got = r === HUNG ? { reason: "andon waiting list did not answer in time" } : readOutput(r);
      } catch (e) {
        got = { reason: `Can't run andon waiting list: ${firstLine(e?.message ?? e)}` };
      }
      if (got.data && got.data.project !== p.project) got = { reason: `andon waiting list answered for ${got.data.project}` };
      if (this.readNo.get(p.key) !== n) return;
      this.reads.set(p.key, got);
      this.buildRows();
      cx.notify();
    });
  }

  // Once every pair was read: what calls you, pair by pair, then what is left for later, pair by pair, each
  // in the output's order. A reserved merge that doesn't call is not shown. The rows then stay as they are.
  buildRows() {
    if (this.rows || this.pairs.some((p) => SLUG.test(p.project) && !this.reads.has(p.key))) return;
    const items = (p) => this.reads.get(p.key)?.data?.items ?? [];
    const row = (p) => (item) => ({ pair: p, item, key: `${p.key}|${item.kind}|${this.key(item)}` });
    this.rows = [
      ...this.pairs.flatMap((p) => items(p).filter((i) => !isLater(i) && !isReserved(i)).map(row(p))),
      ...this.pairs.flatMap((p) => items(p).filter(isLater).map(row(p))),
    ];
    this.arrived = Date.now();
  }

  // The pairs that couldn't be read, each in one line.
  lostPairs() {
    return this.pairs.flatMap((p) => {
      if (!SLUG.test(p.project)) return [`${p.project}: the project's name isn't one andon takes`];
      const r = this.reads.get(p.key);
      return r?.reason && !this.rows?.some((x) => x.pair === p) ? [`${p.project}: ${r.reason}`] : [];
    });
  }

  // Whether the row is in its pair's latest read: a question by its question, a merge or task by kind and issue.
  listed(r) {
    const items = this.reads.get(r.pair.key)?.data?.items;
    if (!Array.isArray(items)) return false;
    return items.some((i) => this.key(i) === this.key(r.item) && i.kind === r.item.kind && !isReserved(i));
  }

  sweepAnswerable(r) {
    const i = r?.item;
    return Boolean(i) && i.kind === "decision" && i.answerable === true && QUESTION.test(String(i.question ?? ""))
      && Array.isArray(i.ask?.options) && i.ask.options.length > 0;
  }

  // Whether a pick or an answer may go to this row now: answerable, in its pair's latest read, not answered here.
  takes(r) {
    return this.sweepAnswerable(r) && this.listed(r) && !this.answered.has(r.key) && !this.answering.has(r.key);
  }

  move(to) {
    const end = this.rows?.length ?? 0;
    const at = Math.max(0, Math.min(end, to));
    if (at !== this.at) this.arrived = Date.now();
    this.at = at;
  }

  // `andon waiting answer <id>#<n> --option <n> --project <slug>` on the machine the row was read on.
  sweepAnswer(r, n, cx) {
    const label = r.item.ask?.options?.[n]?.label;
    if (!this.takes(r) || !label) return;
    this.answering.add(r.key);
    this.failed.delete(r.key);
    cx.spawn(async (cx) => {
      let reason;
      try {
        // The command and its arguments are fixed: the question comes from the output, the option is a number,
        // the project is the pair's, checked against SLUG.
        const got = await within(this.timer, exec("andon", ["waiting", "answer", r.item.question, "--option", String(n + 1), "--project", r.pair.project], { on: r.pair.on, timeout: TIMEOUT_MS }));
        // No answer in time: it may still have written; the command refuses a second answer if it did.
        reason = got === HUNG ? "Not answered in time: andon waiting answer did not come back (it may have written; press Enter to try again)" : answerFailure(got);
      } catch (e) {
        reason = `Can't run andon waiting answer: ${firstLine(e?.message ?? e)}`;
      } finally {
        this.answering.delete(r.key);
      }
      if (reason) this.failed.set(r.key, reason);
      else {
        this.answered.set(r.key, label);
        this.picked.delete(r.key);
        // On to the next row, and the pair read once more; the rows stay in place.
        if (this.rows[this.at] === r) this.move(this.at + 1);
        this.readPair(r.pair, cx);
      }
      cx.notify();
    });
  }

  sweepCopy(r, cx) {
    if (r?.item.kind !== "task") return;
    this.copyFailed.delete(r.key);
    const before = cx.read_from_clipboard?.();
    cx.spawn(async (cx) => {
      const reason = putHandoff(cx, await runHandoff(this.timer, r.item.id, r.pair.project, { cwd: null, on: r.pair.on }), before);
      if (reason) this.copyFailed.set(r.key, reason);
      else {
        this.copied.add(r.key);
        this.timer?.after(COPIED_MS, (cx) => { this.copied.delete(r.key); cx.notify(); });
      }
      cx.notify();
    });
  }

  sweepLink(r) {
    const i = r?.item;
    if (i?.kind === "merge" && i.pr) return i.pr;
    if (i?.kind === "task") return (Array.isArray(i.links) ? i.links : []).find((u) => typeof u === "string" && WEB.test(u)) ?? null;
    return null;
  }

  // The project's Chief of Staff for this row: the pair's own terminal, while it is still live.
  sweepChief(r) {
    return r ? terminals().find((k) => k.address === r.pair.cos && k.state === "live") ?? null : null;
  }

  closeSweep() {
    if (this.overlay) closeOverlay(this.overlay);
  }

  // The sweep's keys. Enter and the digits only pick and answer, and not in the first moments on a row.
  onSweepKey(e, cx) {
    if (e.modifiers?.control || e.modifiers?.alt || e.modifiers?.platform) return;
    const k = e.key, rows = this.rows ?? [], r = rows[this.at];
    if (k === "escape") this.closeSweep();
    else if (!this.rows) return;
    else if (k === "right") this.move(this.at + 1);
    else if (k === "left") this.move(this.at - 1);
    else if (k === "s") { if (r) { if (!this.answered.has(r.key)) this.skipped.add(r.key); this.move(this.at + 1); } }
    else if (k === "c") {
      const chief = this.sweepChief(r);
      if (!chief) return;
      run("agent.focus", { terminal: chief.address });
      this.closeSweep();
    } else if (k === "o") { const url = this.sweepLink(r); if (!url) return; this.openLink(r.key, url, cx); }
    else if (k === "y") { if (r?.item.kind !== "task") return; this.sweepCopy(r, cx); }
    else if (k === "enter" || /^[1-9]$/.test(k)) {
      if (!r || !this.takes(r) || Date.now() - this.arrived < SWEEP.settleMs) { cx.stop_propagation(); return; }
      const options = r.item.ask.options;
      if (k !== "enter") {
        const n = Number(k) - 1;
        if (n < options.length) { this.picked.set(r.key, n); this.failed.delete(r.key); }
      } else if (this.picked.has(r.key)) this.sweepAnswer(r, this.picked.get(r.key), cx);
      // Nothing picked: Enter picks the recommended option, except on a question asking what you like or feel.
      else if (r.item.ask?.kind !== "users") {
        const n = options.findIndex((o) => o.pick);
        if (n >= 0) this.picked.set(r.key, n);
      }
    } else return;
    cx.stop_propagation();
    cx.notify();
  }

  // The keys that do something on this row, for the bottom line.
  sweepHint(r) {
    const keys = [];
    const recommended = r?.item.ask?.kind !== "users" && r?.item.ask?.options?.some?.((o) => o.pick);
    if (r && this.takes(r)) keys.push(this.picked.has(r.key) ? "Enter answer" : recommended ? "Enter pick recommended · 1-9 pick" : "1-9 pick");
    if (r) keys.push("s skip");
    keys.push("←/→ move");
    if (r && this.sweepLink(r)) keys.push("o open");
    if (r?.item.kind === "task") keys.push("y copy for Claude Code");
    if (this.sweepChief(r)) keys.push("c Chief of Staff");
    keys.push("Esc close");
    return keys.join(" · ");
  }

  sweepRow(t, r) {
    const i = r.item, ask = i.ask, k = r.key;
    const label = (text) => div().pt(6).text_size(11).font_medium().text_color(t.dim).child(text);
    const line = (text, color = t.foreground) => div().text_size(13).text_color(color).child(String(text));
    const parts = [];
    const since = Date.parse(i.since), held = i.holds?.length ?? 0;
    parts.push(h_flex().gap(8).items_center()
      .child(div().id("sweep-kind").flex_none().px(6).h(20).flex().items_center().rounded(5).bg(t.raised)
        .text_size(11).font_semibold().text_color(t.foreground).child(KIND[i.kind] ?? String(i.kind)))
      .child(div().id("sweep-title").min_w(0).truncate().text_size(14).text_color(t.foreground).child(`${r.pair.project} · ${i.id} ${i.title ?? ""}`)));
    parts.push(div().id("sweep-meta").text_size(11.5).text_color(t.dim)
      .child([Number.isNaN(since) ? "" : `waited ${duration(Date.now() - since)}`, held > 0 ? `${held} waiting behind` : ""].filter(Boolean).join(" · ")));
    if (isLater(i)) {
      const why = firstLine(i.later), until = typeof i.later_until === "string" ? i.later_until : "";
      parts.push(div().id("sweep-later").text_size(12).text_color(t.muted).child(`Left for later: ${why || "no reason given"}${until ? ` (until ${until})` : ""}`));
    }
    if (ask) {
      parts.push(div().id("sweep-question").pt(6).text_size(14).text_color(t.foreground).child(String(ask.question)));
      if (ask.facts?.length) parts.push(label("Facts"), ...ask.facts.map((f) => line(`· ${f}`, t.muted)));
      if (ask.reason) parts.push(label("Why"), line(ask.reason, t.muted));
      const picked = this.picked.get(k);
      if (Array.isArray(ask.options) && ask.options.length) parts.push(label("Options"), ...ask.options.map((o, n) => div().id(`sweep-option-${n}`)
        .px(6).py(2).rounded(6).text_size(13).text_color(picked === n ? t.foreground : t.muted).when(picked === n, (el) => el.bg(t.raised))
        .child(`${n + 1}. ${o.label}${o.pick ? " (recommended)" : ""}`)));
    } else if (i.reason) parts.push(line(i.reason, t.muted));
    if (i.kind === "task") {
      const steps = typeof i.steps === "string" ? i.steps.trim() : "";
      if (steps) parts.push(label("Steps"), v_flex().id("sweep-steps").gap(2).children(steps.split("\n").map((l) => line(l.trim() ? l : " "))));
    }
    if (i.holds?.length) parts.push(label("Waiting behind it"), line(i.holds.join(", "), t.muted));
    // What became of the row: answered here, gone from the latest read, refused, being answered.
    const answered = this.answered.get(k), read = this.reads.get(r.pair.key);
    let state = null;
    if (answered !== undefined) state = [`Answered: ${answered}`, t.foreground];
    else if (this.answering.has(k)) state = ["Answering…", t.dim];
    else if (read?.reason) state = [`Can't read ${r.pair.project} again: ${read.reason}`, t.blocked];
    else if (!this.listed(r)) state = ["No longer waiting: answered or closed elsewhere", t.dim];
    else if (i.kind === "decision" && !this.sweepAnswerable(r)) state = ["Answer it to the Chief of Staff.", t.dim];
    else if (i.kind === "merge") state = ["Merge it on GitHub.", t.dim];
    if (state) parts.push(div().id("sweep-state").pt(6).text_size(12.5).text_color(state[1]).child(state[0]));
    const failed = this.failed.get(k) ?? this.copyFailed.get(k) ?? this.openFailed.get(k);
    if (failed) parts.push(div().id("sweep-failed").text_size(12.5).text_color(t.blocked).child(failed));
    if (this.copied.has(k)) parts.push(div().id("sweep-copied").text_size(12.5).text_color(t.foreground).child("Copied for Claude Code"));
    return v_flex().id(`sweep-row-${k}`).gap(3).children(parts);
  }

  renderSweep(cx) {
    const t = /** @type {Record<string, `#${string}`>} */ (theme());
    const rows = this.rows, r = rows?.[this.at];
    const body = [];
    const note = (id, text, color = t.dim) => div().id(id).text_size(12.5).text_color(color).child(text);
    if (!this.pairs.length) body.push(note("sweep-note", "No Chief of Staff is running: nothing to read."));
    else if (!rows) body.push(note("sweep-note", "Reading…"));
    else {
      if (this.at === 0) for (const [n, why] of this.lostPairs().entries()) body.push(note(`sweep-lost-${n}`, `Can't read ${why}`, t.blocked));
      // With a project not read, what is empty is only what could be read.
      if (!rows.length) body.push(note("sweep-empty", this.lostPairs().length ? "Nothing is waiting on you in the projects that could be read" : "Nothing is waiting on you"));
      else if (!r) {
        const answered = rows.filter((x) => this.answered.has(x.key)).length, skipped = rows.filter((x) => this.skipped.has(x.key) && !this.answered.has(x.key)).length;
        body.push(note("sweep-done", `All ${rows.length} seen: ${answered} answered, ${skipped} skipped. Esc to close.`, t.foreground));
      } else {
        // Where what calls you ends and what is left for later begins.
        const first = rows.findIndex((x) => isLater(x.item));
        if (this.at === first) body.push(note("sweep-later-start", "From here on: left for later"));
        body.push(this.sweepRow(t, r));
      }
    }
    const count = rows?.length ? (r ? `${this.at + 1} of ${rows.length}` : `${rows.length} of ${rows.length}`) : "";
    return v_flex().id("sweep").track_focus(this.handle).on_key_down((e, cx) => this.onSweepKey(e, cx))
      .size_full().min_h(0).bg(t.background).text_size(13)
      .child(h_flex().h(34).px(16).gap(8).flex_none().items_center().justify_between().text_size(12).text_color(t.dim)
        .child(div().flex_none().child("Waiting on you, one by one"))
        .child(div().id("sweep-count").flex_none().child(count)))
      .child(v_flex().flex_1().min_h(0).px(20).py(10).gap(6).overflow_y_scrollbar().children(body))
      .child(div().id("sweep-keys").h(26).px(16).flex_none().flex().items_center().text_size(11).text_color(t.dim)
        .child(rows ? this.sweepHint(r) : "Esc close"));
  }

  render(cx) {
    if (this.overlay) return this.renderSweep(cx);
    const t = /** @type {Record<string, `#${string}`>} */ (theme());
    const { cwd, on } = this.place();
    if (this.where?.key !== JSON.stringify([cwd, on])) this.refresh(cx);
    else if (this.missed) this.poll(cx);
    const d = this.data;
    const body = [];
    const note = (id, text, color = t.dim) => div().id(id).px(16).py(10).text_size(12).text_color(color).child(text);
    if (!cwd) body.push(note("waiting-note", "No folder in view."));
    else if (this.reason) body.push(note("waiting-reason", this.reason, t.blocked));
    else if (!d) body.push(note("waiting-note", "Reading…"));
    else {
      body.push(this.slotsLine(t, d.slots));
      const chief = this.chiefOfStaff(d.project);
      if (!d.items.length) body.push(note("waiting-empty", "Nothing is waiting on you"));
      else {
        const now = Date.now();
        // What calls you first, in the output's order; what is left for later under its heading, in its order;
        // then the merges you have reserved under theirs.
        const calling = d.items.filter((i) => !isLater(i) && !isReserved(i)), later = d.items.filter(isLater);
        const reserved = d.items.filter(isReserved);
        const rows = calling.length ? calling.map((i) => this.row(t, i, now, chief))
          : [div().id("waiting-none-calling").px(8).py(6).text_size(12).text_color(t.dim).child("Nothing calls you now")];
        const heading = (id, text, n) => h_flex().id(id).px(8).pt(10).pb(2).gap(6).flex_none().items_center()
          .text_size(11).font_medium().text_color(t.dim).child(div().child(text)).child(div().child(String(n)));
        if (later.length) rows.push(heading("waiting-later-heading", "Later", later.length), ...later.map((i) => this.row(t, i, now, chief)));
        if (reserved.length) rows.push(heading("waiting-reserved-heading", "Reserved", reserved.length),
          ...reserved.map((i) => this.row(t, i, now, chief)));
        body.push(v_flex().id("waiting-list").flex_1().min_h(0).px(8).pb(14).gap(2).overflow_y_scrollbar().children(rows));
      }
    }
    const closable = inPanel(), keyboard = this.handle.is_focused();
    return v_flex().id("waiting").track_focus(this.handle).on_key_down((e, cx) => this.onKey(e, cx))
      .size_full().min_h(0).bg(t.background).text_size(13)
      .child(h_flex().h(31).pl(16).pr(8).gap(8).flex_none().items_center().justify_between().text_size(11.5).text_color(t.dim)
        .child(div().flex_none().child("Waiting on you"))
        .child(h_flex().min_w(0).gap(4).items_center()
          .when(Boolean(d?.project), (el) => el.child(div().min_w(0).truncate().child(String(d.project))))
          // The sweep, every project's waits one at a time, as a dialog (ADR-0081 decision 4).
          .child(div().id("waiting-sweep").px(8).h(22).flex_none().flex().items_center().rounded(6).text_size(11.5)
            .text_color(t.foreground).cursor_pointer().hover((s) => s.bg(t.hover)).tooltip("Answer one by one, every project")
            .on_click((_e, cx) => { cx.stop_propagation(); run("mod.open", { name: "waiting" }); })
            .child("One by one"))
          // The inbox's waiting button shows the panel again.
          .when(closable, (el) => el.child(div().id("waiting-close").size(24).flex_none().flex().items_center().justify_center()
            .rounded(6).cursor_pointer().hover((s) => s.bg(t.hover).text_color(t.foreground)).tooltip("Close (Esc)")
            .on_click((_e, cx) => { cx.stop_propagation(); this.closePanel(); cx.notify(); })
            .child(svg(`${CHROME}/x.svg`).size(13))))))
      .children(body)
      .when(keyboard && closable, (el) => el.child(div().id("waiting-keys").h(24).px(16).flex_none().flex().items_center()
        .text_size(10.5).text_color(t.dim).child("Esc close")));
  }
}

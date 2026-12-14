# waiting

What waits on you in the project you are in, as a screen of the right panel beside Files and Changes: pull requests waiting for your merge, decisions a question waits on, and owner tasks ([ADR-0042](../../../docs/adr/0042-owner-waits-do-not-stop-the-line.md) decision 12). You can answer a decision's question here by picking one of its options (decisions 17 and 18); everything else it only shows.

The list is not counted here. The mod runs `andon waiting list --json` in the cell, in the focused pane's folder, and draws its output in its order ([contract.md](../../../docs/contract.md) §25). The command holds the rule of what waits on you and how the parallel slots count, so the Chief of Staff and this pane never disagree (decision 14).

## What it shows

- **Slots** on the first line: `Slots 3/4 working · 2 waiting on you` (`working`, `limit` and `waiting` of the output's `slots`), always in this form and color: waits never stop new issues from starting ([ADR-0065](../../../docs/adr/0065-owner-waits-never-stop-launch.md) decision 6). An older andon's `waiting_full` is not read.
- **One row per wait**, in the output's order (most issues waiting behind it first, then the oldest): the kind (`Merge`, `Decide`, `Do`), the issue's id and title, how long it has waited (`since`), and how many issues wait behind it (`holds`).
- **Later**: the waits the output leaves for later (`call` false: the Chief of Staff marked them, and nothing behind them is in a hurry) come after the rest, under a `Later` heading with their number ([ADR-0062](../../../docs/adr/0062-later-owner-waits.md) decision 8). They don't light the lantern, but they are rows like the others: open one to read it, and answer a decision the same way. Opened, it also says why it was left (`later`) and, when there is one, the day it calls again (`later_until`). With only such rows, `Nothing calls you now` comes before the heading. An output without `call` (an andon older than the field) has no heading: every row is drawn as before. To leave a wait for later or call it now, tell the Chief of Staff; the pane has no button for it (decision 17).
- **Reserved merges:** a merge row whose PR you reserved (GitHub's auto-merge, the output's `reserved`) stays in the list with `· Reserved` on its second line: it no longer waits on you but on Andon's queue, and the slots line's `waiting on you` doesn't count it ([ADR-0068](../../../docs/adr/0068-reserve-then-update.md) decision 13). Opened, it says since when it is reserved and what it waits for: an earlier PR, the checks and the gate on the updated head, the default branch's failing checks, or a conflict.
- **Click a row to open it:** the question, its facts, why it is asked and its options (the recommended one marked), or the reason a merge waits; on a task, the steps from its brief (the brief's text, line by line) and the brief's links, each opening in your browser; the question's number; the issues waiting behind it by id. A merge row has **Open PR** (your browser). Every row has **Go to Chief of Staff** while the project's Chief of Staff (`role=chief-of-staff`, `project=<slug>`) runs on that machine.
- **Answer a decision:** on a decision row the output marks `answerable` (it has options and isn't irreversible), click an option to pick it, then press **Answer "<option>"**. Picking alone writes nothing. The button runs `andon waiting answer <id>#<n> --option <n>` in the folder and machine the row was read from; the command checks the question again and writes the option's `label` as the answer. The row then shows `Answered: <option>` and leaves the list at the next read. If the command refuses (say the question was answered in the conversation meanwhile), the row shows its reason in one line in `blocked` and keeps your pick. A decision without `answerable: true` (an irreversible one, one without options, or an andon older than the field) shows `Answer it to the Chief of Staff.` and no button; so does any answer that isn't one of the options.
- **Copy for Claude Code:** an opened task row has **Copy for Claude Code**. It runs `andon task handoff <id> --project <project>` on the row's machine and puts what it printed on the clipboard unchanged: the task as text you can paste into the Claude Code on your own machine ([ADR-0081](../../../docs/adr/0081-owner-sweep-and-host-handoff.md) decision 9). The button says `Copied` for a moment. If the command fails (a cell whose andon has no `andon task handoff` yet, a task that is no longer open), the row shows the reason in one `blocked` line and the clipboard is left as it was. If the clipboard changed while the command ran (you copied something else meanwhile), or you moved to another folder, nothing is written. Merge and decision rows have no such button.
- **One by one:** the header's `One by one` button opens the sweep (below).
- **Nothing waiting:** the slots line and `Nothing is waiting on you`.
- **When it can't tell:** one line in `blocked` with the reason, and nothing else: the command failed (its first line of error, such as no ledger in this folder), its output isn't JSON, its `version` isn't 1, or the cell's `andon` is missing (update the cell's Andon). When the cell's `andon` doesn't know the command's name (an older or a newer `andon` than this pane: it refuses with exit 2), the line says the two are different versions: reinstall the host parts ([docs/operate.md](../../../docs/operate.md), ADR-0053 decision 9). If the cell is the older one, update it. Its `bin/bootstrap rebuild` puts the parts again when `host-install` was run there by v0.0.18 or later; where `host-install` was last run by v0.0.17 or earlier, run `bin/bootstrap host-install --replace` once after updating. A part you changed stays until `host-install --replace`.

It is not called "Needs you": the inbox's Needs you is terminal states, and a question on the ledger is not a state. Merges stay on GitHub: this pane opens the pull request and never merges.

It runs the command again every 10 s, and when the focused folder or machine changes (one run took about 0.1 s on a ledger of 500 issues). While the App's window is hidden it doesn't run it; it runs it once when the window shows again.

## One by one

The sweep shows what waits on you one wait at a time, in a dialog, across every project, and takes the answers from the keys ([ADR-0081](../../../docs/adr/0081-owner-sweep-and-host-handoff.md) decisions 3 to 8). It is this mod opened as an overlay: open it from the command palette (`Waiting on you: one by one`, the `palette` entry of `mod.json`) or with the pane's `One by one` button. The same rules as the pane hold: the command decides what waits and what may be answered, and the only write is `andon waiting answer`.

- **What it reads:** one `andon waiting list --json --project <slug>` per machine and project where a Chief of Staff runs (a live terminal with labels `role=chief-of-staff` and `project`), as the inbox reads them. A project whose name andon doesn't take, or whose read fails, gets one `blocked` line on the first screen (`Can't read <project>: <why>`), and the rest go on. With nothing to show but such lines, it says `Nothing is waiting on you in the projects that could be read`.
- **Order:** first what calls you, project by project, then what is left for later, project by project, each in the command's order. Projects come in the inbox's order (by name, then machine). A merge you reserved, which doesn't call, isn't shown. At the first row left for later, `From here on: left for later`.
- **One wait:** the kind, the project, the issue's id and title, how long it waited, how many wait behind it, and on a row left for later why. A decision's question, facts, why, and numbered options (the recommended one marked); a merge's or task's reason; a task's steps; the issues waiting behind it. On top, `<n> of <all>`. Past the last row: `All <n> seen: <a> answered, <s> skipped.`
- **Reading:** once when it opens, and once more for a project after an answer to it goes through. Never on a timer: the rows stay where they are while you go through them. A row the new read no longer lists stays, marked `No longer waiting: answered or closed elsewhere`, and takes no answer.

Keys, while the sweep is open (the bottom line names those that work on the row):

| Key | On |
|---|---|
| `Enter` | an answerable decision: with nothing picked, picks the recommended option; with an option picked, answers with it. A question of the kind `users` (what you like or feel) has no default: `Enter` picks nothing there |
| `1`–`9` | an answerable decision: picks that option. Picking alone writes nothing |
| `s` | skips the row (writes nothing) and goes to the next |
| `←` `→` | the previous and the next row |
| `o` | opens a merge's PR, or a task's first link, in your browser |
| `y` | a task: copies its handoff text, as **Copy for Claude Code** does |
| `c` | goes to the row's project's Chief of Staff and closes the sweep |
| `Esc` | closes the sweep |

Answering is `Enter` twice: pick, then answer ([ADR-0042](../../../docs/adr/0042-owner-waits-do-not-stop-the-line.md) decision 17). The answer runs `andon waiting answer <id>#<n> --option <n> --project <project>` on the machine the row was read on, once. When it goes through, the sweep moves to the next row; for 0.7 s after moving to a row, `Enter` and the digits do nothing, so a key pressed in a hurry doesn't answer the next question. When the command refuses (the question was answered in the conversation meanwhile, say), the row shows the reason in one `blocked` line and stays. A command that doesn't come back within 20 s (the App's 15 s and a margin) counts as not answered: a project not read, or `Not answered in time` (it may have written; `Enter` tries again, and the command refuses a second answer). Of two reads of a project, only the newer counts. Back on a row answered here, it shows `Answered: <option>` and takes no second answer. A decision that isn't answerable here (irreversible, or without options) shows `Answer it to the Chief of Staff.`; a merge, `Merge it on GitHub.`.

## Add a key

The App doesn't read a mod's `keys.json`, so the sweep has no key of its own: the palette and the button need nothing from you. To open it with a key too, add this to your own `keys.json` (it doesn't collide with the board's `ctrl-shift-y` or the inbox's `ctrl-shift-j` and `ctrl-shift-h`):

```json
{
  "global": {
    "ctrl-shift-k": "mod.open:waiting"
  }
}
```

## Place it

The `andon` layout (`../layouts/andon.json`) has it as the third block of the right panel's stack, with the id `waiting`:

```json
{ "id": "waiting", "type": "block", "content": { "mod": "waiting" } }
```

The inbox's header has a button (`waiting.svg`) that shows the panel and selects this block (`layout.show` `panel`, then `layout.select` `panel-body` / `waiting`). The tab bar's Files and Changes buttons open their own blocks as before.

To close it, press the close button at the right of its header, or Esc while the pane has the keyboard. That hides the whole right panel (`layout.hide` `panel`), Files and Changes with it, and the shown tab takes the width. What you opened or picked is kept while you stay in the same folder: show it again from the inbox and it is as you left it. Moving to another folder meanwhile starts over there, as it always does. The button and Esc are there only when the block sits in the layout's `panel`.

## What it runs

| Call | When |
|---|---|
| `exec("andon", ["waiting", "list", "--json"], {cwd, on})` | every 10 s and when the focused folder or machine changes; `cwd` is the focused pane's folder, `on` its machine |
| `exec("andon", ["waiting", "answer", question, "--option", n], {cwd, on})` | **Answer** on an answerable decision row, once per press; `question` is the item's `question` from the output (`<id>#<n>`), `n` the picked option's number from 1, `cwd` and `on` where the row was read |
| `exec("andon", ["task", "handoff", id, "--project", project], {cwd, on})` | **Copy for Claude Code** on a task row, and `y` in the sweep; `id` is the item's `id`, `project` the output's `project` (the sweep: the row's project, no `cwd`); what it prints goes to the clipboard (`cx.write_to_clipboard`) |
| `exec("andon", ["waiting", "list", "--json", "--project", project], {on})` | the sweep: once per Chief of Staff's machine and project when it opens, and once for a project after an answer to it goes through |
| `exec("andon", ["waiting", "answer", question, "--option", n, "--project", project], {on})` | the sweep: `Enter` on a picked option of an answerable decision, once per press |
| `exec("xdg-open" \| "open" \| "explorer.exe", [url])` | **Open PR** on a merge row, and a link under a task row's steps (only `http(s)` links); `o` in the sweep |
| `run("agent.focus", {terminal})` | **Go to Chief of Staff**; `c` in the sweep |
| `run("mod.open", {name: "waiting"})` | the header's `One by one` button |
| `closeOverlay(props().overlay)` | `c` and `Esc` in the sweep |
| `run("pane.go", {direction: "left"})`, then `run("layout.hide", {id: "panel"})` | the close button, or Esc while the pane has the keyboard (`pane.go` only then) |

The arguments are fixed: no path or text from the screen goes into a command. A project is the output's `project` or a Chief of Staff's `project` label, and only in the shape of a project's name; an issue id only in the shape of an id. The only write is `andon waiting answer`, and the command, not the pane, decides what may be answered. No `kanban`, no file reads, no `fetch`, no notifications.

## Icon

The inbox's `waiting.svg` is [Lucide](https://lucide.dev)'s `hourglass` (lucide 1.77.0), ISC (`../inbox/LICENSE-Lucide.txt`), with `stroke-width` 1.5 to match the other icons.

## Origin

Written for Andon (ADR-0042). The Later heading (ADR-0062). The sweep and the copy button (ADR-0081). Under Andon's licence (Apache-2.0).

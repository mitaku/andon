# The `kanban/` ledger format

Format version **3** (2026-11-07; version 2 was 2026-11-02). This is the contract between the ledger's CLI (`kanban`, in [`cmd/kanban/`](../cmd/kanban/)) and anything else that reads or writes a ledger — Andon's commands, skills and gate, and boards that read the files directly. Since 2026-11-05 Andon owns the format; this file was copied from herdr-flightdeck's `docs/ledger-format.md` at tag `deck-v0.4.0` ([decisions.md](decisions.md) §7, §12). Where it says *yard*, Andon says *cell* (セル). Andon's reserved keys in `issue.yaml` are in [contract.md](contract.md) §2.

JSON Schemas for editors and checks: [config.v3.schema.json](../schema/ledger/config.v3.schema.json) (`config.yaml`), [issue.v3.schema.json](../schema/ledger/issue.v3.schema.json) (`issue.yaml`), [questions.v3.schema.json](../schema/ledger/questions.v3.schema.json) (`questions.yaml`), [routine.v3.schema.json](../schema/ledger/routine.v3.schema.json) (`routines/<name>.yaml`), [log.v3.schema.json](../schema/ledger/log.v3.schema.json) (a line of `log.jsonl`) and [ready.v3.schema.json](../schema/ledger/ready.v3.schema.json) (what `kanban ready --json` prints). The schemas are the format's reference (as for every contract in Andon, `schema/` is right); this file explains them in prose. Where the two differ, the schemas are right and this file is fixed to match.

**A ledger belongs to one project.** On a yard, a project is `<yard-root>/projects/<slug>/`: a trust boundary with one Chief of Staff, and one or more repositories cloned with ghq. Its ledger is `projects/<slug>/kanban/`, kept out of git. Version 1 put one ledger at the yard's root; see [Changes from version 1](#changes-from-version-1).

**An issue is one card of the ledger** (one folder, `issues/<id>/`): what is wrong and what would show it solved (its brief's done condition). How to solve it is not in the ledger: the agent that takes the issue plans it as one or more tasks (pieces of work) in its report. Version 2 called the card a task (`tasks/<id>/task.yaml`); see [Changes from version 2](#changes-from-version-2).

## Compatibility

- **Readers** must ignore keys they don't know, and must keep working when one issue can't be read (show it as unreadable, show the rest).
- **Writers** must keep keys they don't know, and should keep comments and key order (the Go `kanban` does).
- Adding an optional key or a file is not a format change. Removing or renaming a key, changing a key's meaning or type, or changing the layout is: it raises `version` in `config.yaml` and is announced in this file.
- A reader or writer that finds a `version` it doesn't know (or none, which means 1) must say so and stop, rather than guess.

### Added without a version change

| Date | Added | Where |
|---|---|---|
| 2026-11-02 | `routines/<name>.yaml`, `state/routines.json`, `config.yaml` `timezone`, `task.yaml` `routine` | [Routines](#routines) |
| 2026-11-03 | `task.yaml` `who` (`person`: a person's task) | [`issue.yaml`](#issuesidissueyaml) |
| 2026-11-03 | `coordinator.md`, a reserved file name (moved out of the ledger on 2026-11-06, below) | — |
| 2026-11-03 | `log.jsonl` lines `{"config": …}`, written by `kanban config set` | [`log.jsonl`](#logjsonl) |
| 2026-11-03 | `tasks/<id>/questions.yaml`, the ledger's `library/`, `log.jsonl` lines `{"question": …}` | [Questions](#questions) |
| 2026-11-07 | `questions.yaml` `kind: scope` (`kanban ask --kind scope`) | [Questions](#issuesidquestionsyaml) |
| 2026-11-10 | `issue.yaml` `not_before` (a date; `kanban ready` holds the issue back until then) | [`issue.yaml`](#issuesidissueyaml), [Status rules](#status-rules) |
| 2026-11-10 | `issue.yaml` `session` (the agent's harness session id) | [`issue.yaml`](#issuesidissueyaml) |
| 2026-11-23 | `questions.yaml` `decidedBy` (`kanban answer --decided-by`: who decided the answer) | [Questions](#issuesidquestionsyaml) |
| 2026-12-09 | `kanban phase add` / `set` / `rm`, which write `phases` a row at a time and log `{"config": {"phases.<id>": …}}`; `kanban add --phase` and `kanban set phase=` refuse an id that `phases` has no row for ([ADR-0075](adr/0075-aims-until-v0-1-0.md) decision 14) | [`config.yaml`](#configyaml), [`log.jsonl`](#logjsonl) |

A board that reads the files itself and does not know `not_before` will show such an issue as ready before its day (it ignores a key it doesn't know, as above). The person who keeps such a board should be told once; `kanban ready` is the one place that holds the issue back.

### Moved without a version change (2026-11-06)

The folder, one key and the ids changed at once, for the one ledger there was; `kanban migrate` moves a ledger, and nothing reads the old names ([Moving from `.flightdeck/`](#moving-from-flightdeck)).

| Was | Now |
|---|---|
| `projects/<slug>/.flightdeck/`, `$FLIGHTDECK_ROOT` | `projects/<slug>/kanban/`, `$KANBAN_ROOT`; a folder is a ledger only when `kanban/config.yaml` has a `version` (see [Finding the root](#finding-the-root)) |
| `config.yaml` `coordinator` | `config.yaml` `chief_of_staff` |
| `coordinator.md` in the ledger | the Chief of Staff section of `projects/<slug>/AGENTS.md`, outside the ledger ([ADR-0004](adr/0004-project-layout.md)) |
| ids `<prefix>-<n>` (`A-5`) | ids `<prefix>-<n>` with `n` of four digits (`A-0005`); `A-5` is read as `A-0005` (see [Writing](#writing)). A reviewer's task added since is `<parent>-r<k>` (`A-0005-r1`) |

## Layout

```
<yard-root>/
  projects/<slug>/               the project (its folder name is the slug)
    kanban/
      config.yaml                the ledger's settings
      issues/<id>/
        issue.yaml               the issue's state           (required for an issue)
        brief.md                 what to do                  (optional)
        report.md                what was done, what's next  (optional)
        questions.yaml           what it asks the person     (optional; see Questions)
        library/                 what it produced            (optional)
      routines/<name>.yaml       a kind of work run again and again (optional; see Routines)
      state/routines.json        when each routine last fired, or was first seen (written by kanban)
      library/                   the Chief of Staff's documents for the person (optional)
      log.jsonl                  who changed what, when      (written by kanban)
      .lock                      writers' lock               (an empty file; see Writing)
      .gitignore                 `*`: the ledger stays out of git
  .ghq/<host>/<owner>/<repo>/    the project's repositories (ghq's layout)
```

The ledger's **root** is the folder that holds `kanban/`: the project's folder. Outside a yard, any folder can be a root.

The ledger is not kept in git. The yard keeps the storage across container rebuilds (that is the yard's job, not the ledger's).

### Finding the root

From a working folder, in order:

1. `$KANBAN_ROOT`, if set (it must hold `kanban/config.yaml`). The Chief of Staff sets it for each agent it starts.
2. The nearest folder at or above the working folder that holds `kanban/config.yaml` with a whole-number `version`. `kanban/` is a plain name, so a `kanban/` folder without one (in a product's repository, say) is not a ledger and the walk goes on. Nor is one whose `config.yaml` cannot be read, is not YAML, is past the caps under [Writing](#writing) or is not a mapping: the walk goes on past it too.
3. **From the repository.** Take the main checkout: the parent of `git rev-parse --path-format=absolute --git-common-dir`, so a worktree anywhere (`/workspace/.worktrees/…`) leads to its repository. Walk up from the main checkout. At each folder, look at every `projects/*/kanban/config.yaml` (with a `version`, as in 2) and keep the ledgers whose `repos` match the main checkout (see `repos` below). A project there that cannot be looked at is an error that names it, never left out, because it may list this repository: a `projects/` that cannot be listed, a project folder or `kanban/` that cannot be searched, or a `config.yaml` that cannot be read, is not YAML, is past the caps under [Writing](#writing) or is not a mapping. Stop at the first folder where any match.
   - One match: that ledger.
   - More than one: an error that names them; set `$KANBAN_ROOT`.
   - None, up to the top: go on to 4.
4. **The only project.** Walk up from the working folder. At each folder, look at every `projects/*/kanban/config.yaml` (with a `version`, as in 2), whatever its `repos`. A project whose `kanban/` cannot be searched, or whose `config.yaml` cannot be read, is not YAML, is past the caps under [Writing](#writing) or is not a mapping, counts too, so a broken neighbour is never taken for the only project; a readable `config.yaml` without a `version` does not. A `projects/` that cannot be listed is an error. Like git, it does not look at or above a folder named in `$GIT_CEILING_DIRECTORIES` (the tests fence the cell off with it). Stop at the first folder that holds any ([ADR-0053](adr/0053-command-system.md) decision 20).
   - One: that ledger. On a yard with one project, every folder in it finds that project (the yard's own root, say).
   - More than one: an error that names them; set `$KANBAN_ROOT`, or work in one of them.
   - None, up to the top: there is no ledger.

## `config.yaml`

```yaml
version: 3                      # required
title: sample site             # optional; the slug when absent
prefix: FD                      # issue ids are <prefix>-<n> (FD-0001)
columns: [todo, queued, doing, review, done]
phases:                         # optional, in order
  - { id: P1, title: Attention queue }
repos:                          # the project's repositories, ghq style
  - github.com/<owner>/sample-site
chief_of_staff: t2              # optional; the Chief of Staff's terminal
```

| Key | Type | Default | Meaning |
|---|---|---|---|
| `version` | integer | — | Format version. **Required**: `3`. |
| `title` | string | the slug | A name to show. |
| `prefix` | string | `W` | Prefix of new issue ids. Ids are unique within a ledger only. |
| `columns` | list of strings | `[todo, queued, doing, review, done]` | The statuses, in board order. **The last one means done.** |
| `phases` | list of `{id, title}` | `[]` | Ordered stages, for timeline views. Written with `kanban phase` (below), not by hand. |
| `repos` | list of strings | `[]` | The project's repositories as `<host>/<owner>/<repo>`, the path ghq gives them. A checkout matches an entry when the path of its main checkout ends with `/<host>/<owner>/<repo>` (compared with `/` separators; without regard to case on Windows). |
| `chief_of_staff` | string | — | The terminal of the project's Chief of Staff: its herdr-core address on the ledger's own machine (`t2`). The address changes each time the Chief of Staff is started again; it sets it with `kanban config set chief_of_staff=<address>`, which writes under the lock and keeps comments and key order. |

`phases` is written a row at a time, under the lock, keeping comments and key order ([ADR-0075](adr/0075-aims-until-v0-1-0.md) decision 14). There is no command to change the order:

- `kanban phase add <id> "<title>"` adds a row at the end. It refuses an id already there. The id has no spaces at either end, no comma and no line break; the title is not empty.
- `kanban phase set <id> title="<title>"` changes the title; the row stays where it is. It refuses an id that isn't there.
- `kanban phase rm <id>` takes the row away. It refuses while any issue has that `phase`, done ones too, and says how many; it also refuses while `issues/` or an issue can't be read. It is for a row added by mistake: a phase that is over keeps its row.

All three refuse a change that would leave `config.yaml` unreadable: an alias elsewhere in it that points into the row (`*a` for an anchor `&a` in the row). Such a row is changed by hand.

## `issues/<id>/issue.yaml`

**The folder's name is the issue's id.** An `id` key inside, if present, must match it.

| Key | Type | Meaning |
|---|---|---|
| `id` | string | Same as the folder name. |
| `title` | string | **Required** to be a useful issue; an issue without one is listed with no title. |
| `status` | string | One of `columns`. A value not in `columns` is shown in the first column. |
| `repo` | string | One of `repos`: the repository the issue works in. |
| `parent` | string | Id of the issue this is part of (an epic). |
| `phase` | string | Id from `phases`. `kanban add --phase` and `kanban set phase=` refuse an id that `phases` has no row for; an empty value is no phase. A `phase` written before 2026-12-09 or by hand may name no row: `kanban lint` doesn't look. |
| `after` | list of strings | Ids in this ledger that must be done first. |
| `profile` | string | The yard's profile for the agent (`opus`, `codex`, `reviewer`, …). The yard defines profiles; the ledger only keeps the name. |
| `who` | string | `person`: a person's issue (a decision to make, or work only a person can do). Absent: an agent's issue. Views may show a person's issues apart. |
| `agent` | string | The terminal working on it: its herdr-core address **on the ledger's own machine** (`t3`, not `vps/t3`), the way herdr-core records a `parent`. A tab or terminal name is also accepted by readers. A machine-qualified address (`<machine>/t7`, as herdr-core prints it for a terminal on another machine) may also appear; readers (work-board) already read it that way. |
| `branch` | string | The issue's git branch. |
| `worktree` | string | The issue's worktree folder (`~` allowed). |
| `session` | string | The id of the agent's harness session (a lowercase UUID), so the yard can resume the same conversation after the terminal is lost. The yard writes it; the ledger only keeps it. |
| `links` | list of strings | `http(s)` URLs, or paths relative to the root. |
| `routine` | string | The name of the routine that added it (see Routines). |
| `not_before` | string | A date, `YYYY-MM-DD`: `kanban ready` does not list the issue before that day. Whatever its status. Read in `config.yaml`'s `timezone` (UTC when there is none), so the issue shows from the first moment of that day there. `kanban lint` reports a value that is not a date; such a value hides nothing. |
| `created`, `updated` | string | UTC time, `YYYY-MM-DDTHH:MM:SSZ`. Written as strings (quoted in YAML when needed). |

Any other key is allowed and kept.

**Keys other tools use.** These names are taken by other tools that read and write `issue.yaml` (for example Andon, and the gate that checks a pull request); `kanban` keeps them like any other key and gives them no meaning. Don't use them for anything else.

| Key | Used by |
|---|---|
| `review`, `reviewer`, `review_rounds` | Whether an issue gets an independent review, by which profile, and how many rounds. |
| `must_fix` | The lightest severity of finding the agent must fix. |
| `merge` | Who merges. |
| `machine` | The machine the issue's agent runs on. |
| `estimate` | A rough size of the issue (`small`, `medium`, `large`). |
| `deliverable` | What the issue produces: `pr` (a pull request), `candidates` (a list of candidates, no pull request) or `report` (the report; a pull request is optional). |
| `stacked_on`, `stacked_base` | The issue was started on top of an earlier issue's pull request branch: the earlier issue's id, and the commit the branch was cut from. Unlike the other keys here, `kanban` reads `stacked_on` (see Waiting). |
| `review_base` | On a reviewer's issue: the commit the reviewed diff was counted from. |

### Status rules

- **Done** is the last column (`done` by default).
- **Waiting:** an issue waits on each id in `after` that is missing, unreadable, or not done, except the id its `stacked_on` names when that key is trusted: an issue started on top of an earlier issue's pull request may go to `doing` while the earlier one is still in review. `after` stays as it is. `kanban` trusts `stacked_on` only when the last `log.jsonl` lines that changed `stacked_on` and `stacked_base` were both written by the Chief of Staff's terminal of that time (`chief_of_staff`, followed through the `config` lines; the current `config.yaml` value when there are none), the values are the same as now, and `stacked_base` is a full commit id. Otherwise the earlier issue counts as waited on, as before.
- **Ready:** status is `todo` or `queued`, it waits on nothing, and its `not_before` (if any) is today or earlier. (`kanban ready` lists these; `kanban ready --json` prints them as [ready.v3.schema.json](../schema/ledger/ready.v3.schema.json) says.) `not_before` only hides an issue from `kanban ready`; it changes no status and `after` still holds an issue back as well, so an issue with both shows once both are met.
- `queued` means "added with something to wait for". When the last thing it waits for is done, `kanban done` (or `kanban set <id> status=<last column>`) moves it to the first column. So does `kanban set <id> after=…` when the rewritten `after` leaves nothing to wait for (an empty value removes it); a `status=` in the same command wins, and a `todo` issue given an `after` stays where it is.
- **Needs you is not a status.** It comes from the agent's live state in herdr-core (blocked), never from the ledger. An issue's open questions (see Questions) are in the ledger; they are not a status either.
- Who may change what (for example, that only the Chief of Staff moves an issue to `done`) is not part of the format. The yard's skills decide it.

## `brief.md`, `report.md`, `library/`

- `brief.md`: the issue as given — the problem to solve, the done condition, limits. Not the steps: the agent plans those. Markdown. `kanban add --brief` writes it; `kanban brief <id>` rewrites it and logs the rewrite.
- `report.md`: what was done and what's next, written by whoever works on it (`kanban report`). Markdown; a `## Next` section is the convention for the next step. `kanban report` refuses a stdin that is empty or only white space, and writes neither `report.md` nor a log line. A reviewer's issue (one with a `parent` and a `profile` ending in `-review`) can't move into `review` (`kanban review`, `kanban set <id> status=review`) while its `report.md` is missing or only white space; `--force` moves it anyway.
- `library/`: files the issue's agent produced (images, diagrams, documents). Viewers list and open them; nothing else is assumed.

## Routines

A **routine** is a kind of work defined once and run again and again: look at untriaged issues every morning, check the architecture every night, review what reviews keep finding. Each time its trigger fires, `kanban` adds one issue to the ledger from it. The issue is an ordinary issue: the Chief of Staff starts an agent for it, and the board shows it. Adding routines is a file, not a format change: readers that don't know them ignore them.

People write routines (or the Chief of Staff, on a person's word). `kanban` reads them; nothing else acts on them.

### `routines/<name>.yaml`

The file's name is the routine's name (one plain name, as for ids).

```yaml
title: Look at untriaged issues    # the added issue's title
brief: |                           # the added issue's brief.md
  List the issues in todo with no brief. For each, ...
profile: sonnet                    # optional: the added issue's profile
repo: github.com/x/app             # optional: one of repos
schedule: "0 9 * * 1-5"            # a time trigger: cron's five fields
on: [done]                         # an event trigger: statuses an issue moves into
open: 1                            # at most this many of its issues not done; default 1
paused: false                      # true: never fires
```

| Key | Type | Meaning |
|---|---|---|
| `title` | string | **Required.** The title of each issue it adds. |
| `brief` | string | The `brief.md` of each issue it adds. |
| `profile`, `repo` | string | Copied into each issue it adds. `repo` must be one of `repos`. |
| `schedule` | string | Fires at these times: cron's five fields (minute, hour, day of month, month, day of week), in the time zone of `config.yaml` `timezone`, else UTC. |
| `on` | list of strings | Fires when any issue moves into one of these statuses, except an issue this routine added. |
| `open` | integer | Fires only while fewer than this many of the issues it added are not done. Default 1. This is what keeps a slow routine from piling up issues, and a routine from feeding itself. |
| `paused` | boolean | `true`: never fires. |

A routine needs `schedule`, `on`, or both. A key in the table that is there holds its type: an empty value (`null`) or another type (`on: done`, `open: "2"`) is a problem that `kanban lint` reports, and a routine with a problem doesn't fire. Any other key is allowed and kept.

### Firing

- **Time:** `kanban tick` fires each routine whose `schedule` had a time after its last firing and up to now. Times missed while nothing ran `kanban tick` fire once, not once each. In Andon, the dispatcher runs `kanban tick` once a pass, for a ledger whose `config.yaml` has `chief_of_staff`, also while the Chief of Staff is away (no cron entry; [dispatcher.md](dispatcher.md) §2.1.1).
- **The first time** `kanban` sees a routine with a command that writes the state (`kanban tick`, `kanban routine list`), it records that time in `state/routines.json` as if the routine had fired then, and doesn't fire it. The schedule counts from that time. The routine file's creation and change times are not used.
- **Events:** a `kanban` command that moves an issue into a status (`start`, `review`, `done`, `set status=`) fires, in the same lock, each routine whose `on` lists that status.
- **Each firing**, under the lock: skip it if `paused`, or if `open` of its issues are not done (log the skip). Else add an issue with `title`, `brief`, `profile`, `repo`, `routine: <name>` and status `todo` (the first column), as `kanban add` would, and log it. A skipped firing is still a firing: its time is recorded, so a schedule time that was skipped doesn't fire later.
- `kanban routine run <name>` fires a routine now, by the same rules.
- **`DECK_NOW`:** when this environment variable is set and not empty, `kanban` takes it as the time now (RFC 3339, for example `2026-11-07T09:00:00Z`), so tests can fire routines without waiting for the clock. When it can't be read as RFC 3339, every command, one that only reads included, stops before doing anything with the one line `DECK_NOW "<value>" is not an RFC 3339 time` (exit code 1) rather than falling back to the real time; `help`, `--help` and `--version` still answer.
- `state/routines.json` keeps `{ "<name>": "<UTC time of the last firing, or of when kanban first saw it>" }`, written like any file (atomically, under the lock).

### Config

| Key | Type | Default | Meaning |
|---|---|---|---|
| `timezone` | string | `UTC` | An IANA time zone (`Asia/Tokyo`) for `schedule` and for an issue's `not_before`. |

## Questions

An issue's agent that needs the person to decide something writes the question into the ledger and stops, instead of asking in its terminal. The Chief of Staff gathers the open questions of every issue into one document for the person, writes the answers back, and passes each answer to its agent. The person is not called by each agent's terminal: an open question of the kinds that call the person (a decision) lights the screen's lantern and counts in one line per project above Needs you, and the Chief of Staff's reply only marks its row as unread (Andon's ADR-0043).

The ledger, not the Chief of Staff's memory, is where a question lives: a question is closed only when its agent has received the answer, and anything that drops one (a Chief of Staff's context compacted or restarted, a question missed while gathering, a half-answered document) leaves it open, to be found by the next `kanban questions`.

Adding questions is a file, not a format change: readers that don't know them ignore them.

### `issues/<id>/questions.yaml`

A list, oldest first. Each question is named `<id>#<n>` (`FD-0012#2`).

```yaml
- n: 1
  text: |                         # the question, for the person
    Ship the export as CSV only, or CSV and Excel?
  kind: business                  # optional: which kind of decision point
  asked: "2026-11-03T01:20:00Z"
  askedBy: terminal:t3
  status: received                # open → answered → received
  answer: |
    CSV only for now.
  answered: "2026-11-03T02:05:00Z"
  answeredBy: terminal:t2
  decidedBy: owner                # optional: who decided the answer
  received: "2026-11-03T02:06:00Z"
```

| Key | Type | Meaning |
|---|---|---|
| `n` | integer | **Required.** 1, 2, … within the issue; never reused. |
| `text` | string | **Required.** The question, written for the person: what, why it matters, the options, and the agent's pick. |
| `kind` | string | Optional. `business`, `users`, `promise` or `irreversible`: the call (`business`, `users`, `promise`) and fixed-position stop (`irreversible`) decisions of [design.md](design.md) §1.3; or `line`: a change to the line itself (the gates, roles and rules the work runs on, not the product); or `scope`: which of the candidates a fix issue's agent found it should fix. A `scope` question is for the Chief of Staff, not a decision point for the person: viewers that count what needs the person leave it out. |
| `status` | string | `open` (asked), `answered` (the answer is in the ledger), `received` (the agent has it). |
| `asked`, `answered`, `received` | string | UTC times, as in `issue.yaml`. |
| `askedBy`, `answeredBy` | string | As `by` in `log.jsonl`. |
| `answer` | string | The answer, as the person gave it. |
| `decidedBy` | string | Optional. Who decided the answer, written by `kanban answer --decided-by`: `owner` (the owner answered this question), `chief-of-staff` (the Chief of Staff decided on its own, answered a `scope` question, or closed a question no longer needed), `machine` (a command closed it from facts, as `andon issue settle` and `andon issue merge` do with gate questions). Absent when the writer gave no mark; `answeredBy` says only who wrote it. |

Any other key is allowed and kept.

### The questions' lifecycle

- `kanban ask <id> "<text>"` (the issue's agent): adds an `open` question. The agent then ends its turn and waits.
- `kanban questions` (Chief of Staff): lists the `open` and `answered` questions of the ledger, oldest first; `--open` only the open ones, `--json` for programs. This is where the Chief of Staff starts every time, not from what it remembers.
- `kanban answer <id>#<n> [--decided-by owner|chief-of-staff|machine] "<answer>"` (Chief of Staff): writes the answer; `answered`. The Chief of Staff then passes it to the issue's agent. `--decided-by` writes `decidedBy`; without it no key is written. A value other than the three, and any flag but `--decided-by` and `--json` (a misspelt `--decided_by` among them), and a word before `--` that starts with `-` and a letter (`-decided-by`), are refused and nothing is written. An answer that starts with `-` goes after `--`.
- `kanban received <id>#<n>` (the issue's agent): `received`. The question is closed.
- `kanban done` refuses an issue with an `open` or `answered` question (it says which). `--force` closes it anyway and logs that. `--past <id>#<n>,…` moves past only the questions it names: any other question not received still refuses, also one asked after the caller looked (the check runs under the ledger's lock). `kanban set <id> status=<last column>` checks the same, takes the same `--force` and `--past`, and frees the same issues.
- `kanban review` (and `kanban set <id> status=review`) checks the same when the issue moves into `review` from another status, and takes the same `--force` and `--past`: an issue returned with a question not received would be refused by `andon issue finish` later. An issue already in `review` is not checked again (a question asked there, by the gate, does not stop it).

### What the Chief of Staff does with them

How the Chief of Staff gathers and asks is the yard's skill, not the format. The format makes these checks possible:

- **Every question asked is in the document.** The Chief of Staff's document for the person (a page in the ledger's `library/`) lists the `<id>#<n>` of every question it holds, and the time `kanban questions` was read. A question that is merged with another lists all of their names; its answer is written to each.
- **Nothing is left behind.** After the person answers, `kanban questions --open` lists what is still open; it goes into the next document.
- **Every answer arrives.** A question `answered` but not `received` is one the agent never got.
- **Every stopped agent has asked.** An issue whose agent is stopped (Needs you, or idle with the issue not in review or done) but has no `open` question asked outside the ledger. Viewers that see both herdr-core and the ledger (kanban-board) show it.

## `log.jsonl`

One JSON object per line, appended; each line fits [log.v3.schema.json](../schema/ledger/log.v3.schema.json) and has no other keys:

```json
{"at":"2026-11-02T10:03:00Z","by":"terminal:t3","id":"FD-0012","change":{"status":"doing","agent":"t3"}}
```

`by` is `terminal:<$HC_TERMINAL_ID>` when run in a herdr-core terminal, else the user name. `change` holds the keys that changed (`null` for a removed key), or `{"add": "<title>"}` for a new issue, or `{"report": "write" | "append"}`, or `{"brief": "write"}` for `kanban brief`. A routine's firing logs `{"routine": "<name>", "fired": "<id added>"}` or `{"routine": "<name>", "skipped": "open" | "paused"}` (with no `id`), and `by` is `routine:<name>`. Questions log `{"question": <n>, "status": "open" | "answered" | "received"}` with the issue's `id` (the text and answer are in `questions.yaml`, not in the log); `kanban done --force` past one logs `{"status": "<last column>", "forced": [<n>, …]}`, and `kanban review --force` logs `{"status": "review", "forced": [<n>, …]}`; with `--past`, `forced` holds the named questions it moved past. An issue moved out of `queued` by `kanban done` logs `{"status": "<first column>", "freedBy": "<id>"}`. One moved out by `kanban set <id> after=…` logs the status in the same line as the `after` change: `{"after": [<ids>] | null, "status": "<first column>"}`. `kanban config set` logs `{"config": {"chief_of_staff": "<address>" | null}}` (with no `id`; lines from before 2026-11-06 say `coordinator`). `kanban phase add` and `set` log `{"config": {"phases.<id>": "<title>"}}`, and `kanban phase rm` logs `{"config": {"phases.<id>": null}}` (with no `id`). `kanban migrate` logs `{"migrate": {"from": ".flightdeck", "ids": {…}}}` (with no `id`). `kanban set` refuses the keys `add`, `report`, `brief`, `question`, `forced` and `freedBy`, which only these commands write, so a line it logs can't take their shape.

## Writing

- **Take the lock** for any write: an OS lock on `kanban/.lock` (`flock` on Linux and macOS, `LockFileEx` on Windows), held while you read the issue again, change it and log the change. The file stays (empty). Readers don't lock.
- **Write atomically:** to a temporary file beside the target (`<file>.tmp-…`), then rename it over the target.
- **Ids:** under the lock, the next id is `<prefix>-<n+1>` with the number zero-padded to four digits (`W-0001`, `W-0012`), where `n` is the highest number among the existing issue folders with that prefix. Padded ids sort by name in number order (`ls issues/`, boards); past `W-9999` the number only grows (`W-10000`) and that order breaks. An id and the `prefix` are each one plain name: no `/`, `\`, `:`, and not `.` or `..`.
- **A reviewer's ids:** an issue added with `--parent <id>` and a `--profile` ending in `-review` (a reviewer of that issue) is `<parent>-r<k>` for round `k` (`W-0005-r1`, `W-0005-r2`) and takes no number from the sequence. `k` is `--round <k>` when given (Andon's dispatcher gives its round; an issue already there is an error), else one more than the parent's reviewer issues so far. `kanban lint` checks that such an id's `parent` is `<parent>` and its `profile` ends in `-review`, and that every issue folder is named as `kanban` writes ids (not `W-5` or `W-0005-r01`, which every command would read as another issue). Reviewer issues added before 2026-11-06 took a number (`W-0006` reviewing `W-0005`); they stay so and read as before.
- **Reading ids:** an id typed or found as `<prefix>-<digits>` names the issue with that number, however many digits: `W-5`, `W-05` and `W-0005` are the same issue, and `W-5-r1` is `W-0005-r1`. `kanban` takes them so in its arguments (`<id>`, `<id>#<n>`, `--parent`, `--after`, `parent=`, `after=`) and in `log.jsonl`, whose lines written before the move to four digits keep `W-5`. It always shows and writes `W-0005`.
- **Stay inside:** don't follow symbolic links inside `kanban/`; `kanban` refuses an issue folder, `issue.yaml`, `report.md` or the lock that is a link, so nothing is written outside the ledger. It doesn't read through one either: an issue whose `issue.yaml` is a link (or points nowhere) is unreadable, and `kanban show` refuses an issue whose `brief.md` or `report.md` is one.
- **Aliases:** YAML aliases in `config.yaml`, `issue.yaml`, `questions.yaml` and `routines/<name>.yaml` are read as the value they name, and `--json` writes each one in an issue or its questions out so. A file whose aliases add more than 64 KiB when opened so, counting the indent `--json` gives each level (nested aliases, an alias of a deep value, or an alias inside its own anchor), is unreadable, as a file that doesn't parse.
- **Depth:** `--json` indents each level, so a deeply nested file grows as its depth squared even without aliases. A file whose values nest, as written, more than 32 levels deep (the document is level 0, its top mapping or list level 1) is unreadable, as a file that doesn't parse. The four files written by `kanban` nest a few levels.
- **The same caps everywhere:** the two caps above hold for every reader of these four files: `kanban`, and Andon's readers that read them without `kanban` (`config.yaml` with `ReadConfig`, the others with `DecodeYAML` or `CheckYAML`, all in `internal/ledger/`). So they all take the same file for unreadable. For what the search for the root does with an unreadable `config.yaml`, see [Finding the root](#finding-the-root).
- Prefer `kanban` to writing files by hand; it does all of the above. Editing an `issue.yaml` in an editor is fine when no `kanban` is writing the same issue.

## `.gitignore`

`kanban init` writes `kanban/.gitignore` with one line, `*`, so the ledger stays out of whatever repository holds the project's folder.

## Moving from `.flightdeck/`

`kanban migrate [--root dir]` (root as for `kanban init`) moves a ledger from `<root>/.flightdeck/` to `<root>/kanban/`, once. It stops, and changes nothing, when `kanban/` is already there, when `config.yaml` isn't version 2, when a `task.yaml` can't be read or a task folder is a symbolic link, when the dispatcher state can't be read as the dispatcher's state, when the `project.json` it would draft (below) wouldn't pass Andon's reader, or when a task is `doing` or `review` (a worktree, branch, terminal and Space carry its id; finish those first). Otherwise it:

1. renames, in each `task.yaml`, `id`, `parent` and `after` to four-digit ids, then each `tasks/<id>/` folder (with its `library/`);
2. renames `config.yaml` `coordinator` to `chief_of_staff` (value, comments and place kept);
3. moves the folder to `kanban/` (`.gitignore` stays `*`);
4. appends `coordinator.md`, if there is one, to `<root>/AGENTS.md` under `## Chief of Staff` and removes it;
5. renames the moved ids in Andon's dispatcher state for the project (`$XDG_STATE_HOME/andon/dispatcher/<slug>.json`, else `~/.local/state/…`): keys and strings that are an id, or an id followed by `#`, `@` or `|`;
6. when `<root>/project.json` is missing, writes a draft of it for the person to check and commit: `version` 1, `project` (`config.yaml` `title`, else the folder's name, and `prefix`), `repos` (`config.yaml` `repos`), `delegation` (`<root>/delegation.json` as it is, which stays) and, when there is a repo, `signals` with one line that reads main's CI failures `now` (`{"source": "github-ci", "weight": "now"}`, as `andon project create`'s draft has; remove it before committing if it isn't wanted). The shape is Andon's [project.schema.json](../schema/project.schema.json); kanban commits nothing. The draft is checked with Andon's reader before anything moves, because a `project.json` Andon can't read leaves the project with no delegation once it is committed, and `kanban migrate` runs once, so it would not draft it again;
7. logs `{"at", "by", "migrate": {"from": ".flightdeck", "ids": {old: new}}}`.

`log.jsonl`, `brief.md`, `report.md` and the questions keep the ids they were written with (the readers take `A-5` as `A-0005`). Routines name no task ids. Branch and worktree names are not changed.

The moved ledger is **format 2** (`tasks/<id>/task.yaml`), which this `kanban` doesn't read: move it to format 3 by hand next ([Changes from version 2](#changes-from-version-2)). `kanban migrate` doesn't move format 2 to 3, and on a `kanban/` that is already format 2 it stops with the same line as every other command.

## Reading a whole yard

A view of every project (the yard project's) reads each `<yard-root>/projects/*/kanban/` as its own ledger. Ids are only unique within a ledger, so such a view names an issue as `<slug>/<id>`. `after` and `parent` don't reach across ledgers.

## Changes from version 2

Version 3 (2026-11-07, [ADR-0008](adr/0008-issue-naming.md)) renames the ledger's card from *task* to *issue*: an issue holds the problem to solve and its done condition; the tasks (pieces of work) an agent plans for it stay in its report, not in the ledger. Only names changed; the keys inside each file, the ids, `log.jsonl` and the commands' names and arguments did not.

| Version 2 | Version 3 |
|---|---|
| `tasks/<id>/` | `issues/<id>/` |
| `tasks/<id>/task.yaml` | `issues/<id>/issue.yaml` (same keys) |
| `config.yaml` `version: 2` | `version: 3` |
| `kanban show <id> --json`: `{"task": {…}, …}` | `{"issue": {…}, …}` (`kanban list --json` and `ready --json` stay a list) |
| Text: `ok (3 tasks)`, `no task W-0001`, … | `ok (3 issues)`, `no issue W-0001`, … |
| [`schema/ledger/`](../schema/ledger/) `*.v2.schema.json`, `task.v2.schema.json` | `*.v3.schema.json`, `issue.v3.schema.json` |

There is no migration, and nothing reads version 2: every `kanban` command, `kanban migrate` and `kanban lint` included, stops on a version 2 ledger with the one line `config.yaml is format 2; move it by hand (docs/operate.md)` (exit code 1; nothing is written). Move it by hand, one ledger at a time, with no issue in `doing` or `review` (finish those first: their terminals carry the old names). In the ledger, that is:

1. `mv kanban/tasks kanban/issues`, then each `issues/<id>/task.yaml` to `issue.yaml`.
2. `config.yaml`: `version: 2` to `version: 3` (comments and the other keys stay).
3. The values Andon wrote in `library/` that name a task: in `issues/*/library/report.json`, `"to": "task"` to `"to": "issue"`; in `issues/*/library/questions/*.json`, `"from": "task"` to `"from": "issue"` (none there: skip it). `kanban` doesn't read these; Andon does ([contract.md](contract.md)).
4. `kanban lint` passes.

`log.jsonl`, `brief.md` and `report.md` stay as they were written. What Andon keeps outside the ledger (its dispatcher state, `project.json`, the board's mods) is in [operate.md](operate.md).

## Changes from version 1

| Version 1 | Version 2 |
|---|---|
| One ledger at the yard's root, for every project | One ledger per project, at `projects/<slug>/kanban/` |
| `config.yaml` `projects`: name → folder | Removed. The ledger is the project; `repos` lists its repositories |
| `task.yaml` `project` | Removed. `repo` names the repository |
| — | `config.yaml` `title`, `coordinator` (`chief_of_staff` since 2026-11-06); `task.yaml` `profile` |
| `version` optional | `version: 2` required |
| `.gitignore`: `.lock`, `*.tmp-*` | `.gitignore`: `*` (out of git) |
| Root: env, up, up from the main checkout | Root: env, up, then the project whose `repos` match the main checkout |

There is no migration: a version 1 ledger is refused with a message. Move its tasks by hand, one project at a time.

# context-header

A pane header that says which work you're looking at and what it waits for, so you don't have to read back through the terminal.

- **Line 1:** the program's icon, the name (for an Andon issue's agent or reviewer, `<id> <title>` from its labels, `CE <id> <title>` for a Chief Engineer; else a tab you named, else the agent's own title, else the program), sub-agents if any, how long it has been in its state, and the status mark (Permission / Question / Auth while blocked, a spinner while working, a dot when done, a ring when idle).
- **Line 2:** only what Herdr App doesn't show and only Andon knows. While the agent is blocked and says why, its message; else, for an Andon issue's worker or reviewer, its project (the `project` label; a Chief of Staff's or Chief Engineer's Space is already named after the project). Since Herdr App 0.1.19 the App's own pane header shows the folder and branch, and its tabs and Spaces show the rest, so line 2 no longer shows machine, space, tab, branch or folder. A plain shell's line 2 is empty.
- Hover: split right, split down, zoom and close, as Herdr's own header has. Click: focus the pane.

For a plain shell it shows the terminal's title.

## Place it

The `andon` layout (`../layouts/andon.json`) uses it for every pane. In your own layout, set the tab block's pane header to it, 46px high:

```json
"header": { "content": { "mod": "context-header" }, "height": 46, "position": "top", "reveal": "always" }
```

## What it runs

| Call | When |
|---|---|
| `run("pane.focus", {pane})` | clicking the header |
| `run("pane.split", {direction, pane})`, `run("pane.zoom", {pane})`, `run("pane.close", {pane})` | the hover buttons |

It reads `panes()`, `terminals()` and `spaces()`. No `exec`, no file reads, no network, and it writes nothing to `hc`. Icons are Herdr's (`mods/pane/`, `mods/workspace-chrome/`), referenced, not copied.

## Origin

Copied from herdr-flightdeck (a private repository that Andon came out of) `herdr-app/mods/context-header` at commit `afc57ac5ec85d3123cbf5c067a9cd4ee3cf5b268`. Changed for Andon: an Andon issue's terminal is named from its `project`, `role`, `issue` and `title` labels (the names the andon mod gives Spaces and tabs, ADR-0002 and ADR-0003), and line 2 shows only what the App doesn't (the blocked message or the Andon project). The preview picture was not copied. Under Andon's licence (Apache-2.0).

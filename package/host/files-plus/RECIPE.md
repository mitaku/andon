# Files plus

Herdr's Files panel with picture and diagram previews: browse the focused pane's folder, click an image or a Mermaid file and see it, also when the folder is on another machine.

## What you see

Herdr's Files panel as shipped: a 42px header (back arrow, "Files", the file's path), the folder tree, git marks. With the block's prop `bare: true` (a Files embedded in a layout), no frame or rounded corners and a 32px header, as Herdr's Files does. A picked image shows centered under the header, at most the panel's width, scrolling if tall. While it loads: "Loading file…"; on failure the reason in `dim` (for example "Too large to copy (6.2 MiB)").

## How it behaves

- Image extensions: png, jpg, jpeg, gif, webp, bmp, svg (case-insensitive). Other files behave as in Herdr's Files.
- The picture is copied into `cache/files-plus/<ms>-<tag>-<hash>.<ext>` under the app home and drawn with `image()`. The hash is FNV-1a over machine, path, size and modification time; a cached file with the same hash is reused. The tag is a count shared by every panel in the VM (`globalThis[Symbol.for("andon.filesPlus.copies")]`, as the git scans are shared), in hex, then 6 random hex digits: two copies of one picture started in the same millisecond write different files, and a failed one removes only its own.
- Mermaid files (`.mmd`, `.mermaid`): read by files-plus's own checked read (`readOpened`), drawn with Pele's `render()` in the mod, CSS variables in the SVG replaced by theme colors (`--pele-bg` background, `-fg` and `-line` foreground, `-muted` muted, `-surface` surface, `-surface-alt` raised, `-border` border, `-accent` accent), root `width`/`height` rewritten to fit the panel, and written as text to the cache (`<ms>-<hash>.svg`, hash of text, theme and width). Errors show up to 4 lines of Pele's message.
- Markdown (`.md`, `.markdown`): opens rendered; a 11.5px **Source** / **Preview** text button after "Files" switches to Herdr's source view and back. The text is cut into blocks in order: Markdown runs for `TextView.markdown` (selectable, links handled), ```` ```mermaid ```` fences drawn like Mermaid files, and lines that are only `![alt](path)` (a relative path) shown as pictures found relative to the Markdown file. Fences of other languages, and image-looking lines inside them, stay Markdown. Blocks are 10px apart, the column has 14px padding; a block still loading reads "Drawing diagram…" / "Loading image…", a failed one shows its message on `surface`.
- Open in browser on a page: the file itself here; a copy in the cache, made as a picture's, from another machine or with the terminals in WSL (Windows can't open the distribution's path as given). When it can't open, the reason shows in the page's top line (`ansi1`).
- Links in Markdown: `http(s)` URLs open with `explorer.exe` / `open` / `xdg-open` (nothing else is passed), and when that fails the reason shows above the blocks (11.5px, `ansi1`); other links resolve against the Markdown file (or the folder root, for absolute paths inside it) and open in the panel; a link leaving the folder does nothing.
- At start, cache files older than 7 days and all but the newest 50 are removed.

## Built from

- A copy of Herdr's `files` mod as shipped in herdr-app 0.1.21 (Apache-2.0, LICENSE beside it), with asset paths moved to `mods/files-plus/`. The icons and `mod.json` are unchanged since 0.1.10.
- Taken from 0.1.21 into the copy, as shipped: one git scan per repository shared by every Files copy in the window (`globalThis[Symbol.for("herdr.repoStatus.v2")]`), scans spaced out when they are slow (at least 10 s apart, up to 60 s after a slow one), no scan started while the window isn't focused except the one when the panel opens or moves to another folder, the folder watch marking the folder dirty instead of refreshing at once, and a 500 ms check (`refreshIfDue`) in place of the 10 s refresh; git marks for untracked files inside untracked folders (`--untracked-files=all`); folders on another machine listed with PowerShell there when it has no `sh` (remote Windows); local listing with `sh` when the app runs its terminals in WSL (`settings().wsl`); PowerShell's output read as UTF-8 and links to folders shown as folders; paths joined with `under()` (a root of `/`); the file preview in the terminal font (`Editor.font_family` / `text_size`); the `bare` prop.
- Kept from files-plus over the copy: the previews (pictures, Mermaid, Markdown, HTML and its Open in browser), their header buttons, the cache and its pruning at start, the refusal of symbolic links in files-plus's own reads, and the quoting of PowerShell arguments in files-plus's own programs (`psQuote`). Herdr's folder listing now does the same quoting itself, so the copy keeps Herdr's line.
- Where files-plus's own programs run (`own()`): as Herdr's listing chooses. PowerShell here on Windows unless the terminals run in WSL (`settings().wsl`: `exec` then runs in the distribution), PowerShell on another machine whose `sh` doesn't start ("cannot start sh: program not found", a remote Windows), `sh -c` with a fixed script elsewhere (with `{on}` for another machine).
- Size and time: read from the opened file (`openSh`, `openPs`): `stat -L -c "%s %Y" /dev/fd/3` through `sh` (`stat -f "%z %m" <&3` where `stat` has no `-c`, as on macOS), the stream's `Length` and the time of `Get-Item -Force` (hidden files too) through PowerShell. Only a regular file goes on: `test -f` before and after it is opened (as Herdr's own remote reads do), a `FileInfo` in PowerShell; else "Not a regular file: not read". A size of 0, or base64 that comes back empty, is "This file is empty".
- Bytes: the opened file's `CopyTo` into the cache here on Windows without WSL; otherwise base64 of the opened file where it is (`base64 <&3` through `sh`, its line breaks removed there as it prints, since not every `base64` has `-w`, and its failure kept as the exit code; `[Convert]::ToBase64String` through PowerShell on a remote Windows), written as text with `fs.writeFile`, decoded here: `[Convert]::FromBase64String` + `WriteAllBytes` on Windows without WSL, else `sh -c 'base64 -d "$1" > "$2"'` with the cache folder as `cwd` and the two names in it (in WSL, `exec` turns that Windows folder into the distribution's path). The `.b64` text is removed in a `finally`, and the copy too when the copy failed or threw.
- The system's opener (`openWith`): a rejected `exec` is "Cannot start <program>: <reason>"; an exit other than 0 is the first 4 lines of stderr, or "<program> failed (exit N)". `explorer.exe` exits 1 even when it opened, so 1 with an empty stderr counts as opened.

## Watch out

- `TextView.markdown` draws no images, neither app-home-relative nor absolute: cut images out as their own blocks.
- `on_link_click` replaces TextView's own link opening, so web links need opening by hand; pass only `http(s)` URLs to the system opener.
- Herdr's SVG drawing ignores CSS variables: Pele's raw SVG draws black shapes. Resolve them first.
- `image()` draws an SVG at the size its root element says; `.w()`/`.h()` don't scale it. Write the size into the file.
- `on_size_change` reports the panel as shown; sizes a mod sets are multiplied by the app's zoom (`settings().zoom`). Divide by it.
- The panel's width can arrive after a diagram was drawn: draw again when the width used differs.

- In herdr-app 0.1.10 `fs.writeFile` with a `Uint8Array` (or `Buffer`) writes an empty file; strings work. Hence the programs above.
- `image()` takes a path relative to the app home, not an absolute path.
- `exec` output is capped at 8 MiB, so base64 allows about 6 MiB; the limit is 5 MiB. Measured with hc 0.1.17 (`hc exec`, here and through a machine added with `hc machine add --via`): stdout is cut at 8,388,608 bytes both ways ("output cut: kept the first 8 MB of stdout"); `base64 -w0` of a 6 MiB file came back whole and one of 6,200 KiB was cut. The App's `exec` path and a real ssh machine were not measured.
- Keep the block id `files` in layouts: the tab bar's Files button opens the panel by that id.
- The copy needs herdr-app 0.1.19 or newer, the oldest app whose mod API has everything the 0.1.21 code calls (the `bare` embedding came in 0.1.19). On an older app the panel doesn't load.
- With the terminals in WSL, `exec` runs every program in the distribution (PowerShell isn't there) while `appHome()` stays a Windows path: hand `sh` the cache folder as `cwd`, not as an argument. The same choice of `sh` or PowerShell must hold for files-plus's own reads as for Herdr's listing, or a picture or diagram shows the program's error where the listing works.
- A remote Windows machine without `sh` is known only by the error `exec` rejects with; any other error (an unreachable machine) is not a reason to try PowerShell.
- To take a newer Herdr Files: diff `defaults/mods/files/main.js` between the tag in "Built from" and the new tag in herdrdev/herdr-app, carry the diff into the copy, and check that `diff <new main.js> main.js` shows only the previews' lines.

## Done when

- `herdr-app check` passes.
- `node --experimental-vm-modules tests/host/screen.mjs` passes (the copy's shared scan, remote Windows listing and `bare`; pictures and diagrams on a remote Windows machine, with the terminals in WSL, on Windows and on Linux).
- Clicking a png in a local folder shows it; clicking one in a folder on another machine shows it.
- A picture over 5 MiB shows "Too large to copy".
- A FIFO named like a picture shows "Not a regular file: not read" at once; an empty picture shows "This file is empty"; neither leaves a file in the cache.

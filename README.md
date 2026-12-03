# inkwell

Notes that are plain markdown files in a folder you own. Instant search, `[[backlinks]]`, a saved version of every change, and a save that cannot half-write a file. No cloud, no account, no network calls. One small program.

![Writing a note: the list on the left, the markdown in the middle, the notes that link here on the right](docs/1-write.png)

## Start here on Windows

Download `inkwell-0.1.1-windows-amd64.zip` from the [latest release](https://github.com/lumiocraft/inkwell/releases/latest), unzip it and double-click `inkwell.exe`. No Go needed.

Or build it once from source, which takes about a minute and needs Go installed ([go.dev/dl](https://go.dev/dl/), the Windows installer):

1. On the repository page, click the green **Code** button, then **Download ZIP**.
2. Right-click the ZIP and choose **Extract All**. You get a folder named `inkwell-main`.
3. Open that folder, hold **Shift** and right-click an empty part of it, then choose **Open PowerShell window here** (Windows 11: **Open in Terminal**).
4. Build it once:

   ```powershell
   go build -o inkwell.exe .
   ```

5. Start it on a folder of notes:

   ```powershell
   .\inkwell.exe -dir notes -open
   ```

   The folder is created if it does not exist, and your browser opens the note list. Use any folder you like, for example `-dir $HOME\Documents\notes`.

`Ctrl+K` searches, `Ctrl+S` saves now. To close it, stop the PowerShell window with `Ctrl+C`.

## What it does

- **Your files stay yours.** Each note is a normal `.md` file. Open the folder in any editor, sync it with any tool, put it in git. inkwell picks up outside edits on the next look.
- **Search as you type.** Every word you type must match; titles and file names rank first. The index lives in memory and rebuilds from the folder in a blink.
- **Backlinks.** Write `[[Garden]]` in a note and the Garden note lists it under Backlinks. Links ignore case and accept `[[name|label]]` (Preview shows the label). Two notes with the same title resolve to the first by name. A link to a note that does not exist yet shows in red; click it to create the note.
- **History.** Before a save replaces a file, the old text is kept in `.inkwell/history/`. Pick a version in the History tab to read it and restore it. The newest 200 versions per note are kept.
- **It does not lose data.** See the list below.

![Search results with matches highlighted](docs/2-search.png)

## How it protects your text

- Saves go to a temp file in the same folder, are flushed to disk, then renamed over the note. A crash leaves either the old file or the new one, never half of each.
- The previous version is copied into history before it is replaced. If that copy fails, the save is refused and the note is untouched.
- If the file changed on disk after you opened it (another editor, a sync tool), inkwell refuses to overwrite it and offers three choices: keep both (your text goes to a "conflict copy" note), overwrite with yours (the disk version stays in History), or load the disk version (your text goes to an "unsaved copy" note).
- Delete moves the file to `.inkwell/trash/`. Nothing is erased.
- The editor saves 0.7 seconds after you stop typing, on Ctrl+S, when you switch notes and when you close the tab.
- If a save fails (conflict, full disk), inkwell will not switch notes, create a note or delete one while your text is unsaved. The warning stays up. If you close the tab after a conflict, your text is written to a separate "conflict copy" note instead of over the file.
- The server only answers `localhost`, `127.0.0.1` and `::1`, and refuses writes that come from another web page.

![The History tab showing an older version of a note](docs/3-history.png)

## Run it

You need [Go](https://go.dev/dl/) 1.22 or newer.

```sh
git clone https://github.com/lumiocraft/inkwell.git
cd inkwell
go run . -dir ~/notes -open
```

Or build a single program: `go build -o inkwell .` (add `GOOS=windows` for `inkwell.exe`). Tag builds set the version with `-ldflags "-X main.version=..."`; `inkwell -version` prints it.

| Option | Default | |
| --- | --- | --- |
| `-dir` | `notes` | Folder with your `.md` files. Created if missing. Sub-folders work: `ideas/garden`. |
| `-addr` | `127.0.0.1:8484` | Where to listen. Keep it on localhost. |
| `-open` | off | Open the app in your browser. |

Keys: `Ctrl+K` search, `Ctrl+S` save now.

## Markdown

Headings (`#`, `##`, `###`), **bold**, *italic*, `code`, fenced code blocks, lists, quotes, rules, `[links](https://example.com)` and `[[note links]]`. HTML in notes is shown as text, never run.

## Layout

```
store.go     notes on disk, index, search, backlinks, history, atomic save
server.go    local JSON API and the embedded web app
web/         the app (plain HTML, CSS and JavaScript, no build step)
web/lib.js   markdown, escaping and search highlighting (no DOM, tested in Node)
*_test.go    tests for saving, conflicts, history, trash, search, backlinks, the API
tests/       lib.test.js (page helpers) and e2e.js (real Chrome: autosave, conflict, note switch)
```

## Known limits

- It is a local web app, not a native window. Open it in your browser.
- Search is a plain word match, not fuzzy and not full-text ranking. It is fast for thousands of notes; it has not been tried on hundreds of thousands.
- The screenshots are real pages of the running app rendered by headless Chrome against a demo folder. `tests/e2e.js` drives the same app in Chrome: it types, waits for autosave, edits the file behind its back, and checks that switching notes, New and Delete are refused while text is unsaved and that Keep both works. It runs in CI on Linux only. Run it yourself with `go build -o inkwell . && INKWELL_BIN=./inkwell node tests/e2e.js`.
- No images, tables or sync features. Use any sync tool on the folder; conflicts are handled as described above.

## License

MIT, see [LICENSE](LICENSE).

---

Made by Lumiocraft - https://github.com/lumiocraft

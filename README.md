# Tidy Downloads

A free app for Mac and Windows that shows your Downloads folder grouped by format, and copies files where you want them. It never moves, changes or deletes the originals.

**Download it:** https://praveenchourasia01.github.io/tidy-downloads/

The website also explains the warning your computer shows the first time.

## How it behaves

- Virtual folders (PDF, JPEG, DOCX and so on) exist only inside the app.
- Copying a file removes it from its virtual folder. It still shows in Downloads.
- A copy never replaces another file. If the name is taken, it gets a number.
- Undo removes a copy only if the original is still there and neither has changed.
- Folders inside Downloads, hidden files and unfinished downloads are not shown.

## Build it yourself

You need Go 1.27 and [Wails 2](https://wails.io).

```bash
wails build
```

Run the tests with `go test ./...`. To try the app on sample files, set `TIDY_TEST_HOME` to a folder that contains its own `Downloads`, `Pictures` and `Documents`.

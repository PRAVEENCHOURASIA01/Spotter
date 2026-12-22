# Tidy Downloads

A free app for Mac and Windows that shows your Downloads folder grouped by format, and copies files where you want them. The originals stay in Downloads until you delete them.

**Get it:** https://praveenchourasia01.github.io/tidy-downloads/

On a Mac, paste this into Terminal. Run it again to update.

```bash
curl -fsSL https://praveenchourasia01.github.io/tidy-downloads/install.sh | bash
```

## How it behaves

- Virtual folders (PDF, JPEG, DOCX and so on) exist only inside the app.
- Copying a file removes it from its virtual folder. It still shows in Downloads.
- Delete asks first, then moves files from Downloads to the Trash or Recycle Bin. Copies saved elsewhere stay.
- A copy never replaces another file. If the name is taken, it gets a number.
- Undo removes a copy only if the original is still there and neither has changed.
- Folders inside Downloads, hidden files and unfinished downloads are not shown.

## Build it yourself

You need Go 1.27 and [Wails 2](https://wails.io).

```bash
wails build
```

Run the tests with `go test ./...`. To try the app on sample files, set `TIDY_TEST_HOME` to a folder that contains its own `Downloads`, `Pictures` and `Documents`.

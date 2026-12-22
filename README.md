# Tidy Downloads

A free app for Mac and Windows that shows your Downloads in folders by type, moves files where you want them, and clears out duplicates.

**Get it:** https://praveenchourasia01.github.io/tidy-downloads/

On a Mac, paste this into Terminal. Run it again to update.

```bash
curl -fsSL https://praveenchourasia01.github.io/tidy-downloads/install.sh | bash
```

## How it behaves

- Virtual folders (Images, PDFs, Documents and so on) exist only inside the app.
- Moving a file takes it out of Downloads. Undo puts it back, until you close the app.
- A move never replaces another file. If the name is taken, the file gets a number. If the very same file is already there, the one in Downloads goes to the Trash.
- Moving to another drive makes a copy there, then puts the original in the Trash.
- Delete moves files from Downloads to the Trash or Recycle Bin.
- Duplicates are files with the same name and exactly the same content. `photo.png` and `photo (1).png` count as the same name. Only files directly in Downloads are compared, so files used by other apps are never suggested.
- Folders inside Downloads can be moved and deleted whole. Hidden files and unfinished downloads are not shown.
- The app goes online only to ask GitHub, once each time it opens, whether there is a newer version.

## Build it yourself

You need Go 1.27 and [Wails 2](https://wails.io).

```bash
wails build
```

Run the tests with `go test ./...`. To try the app on sample files, set `TIDY_TEST_HOME` to a folder that contains its own `Downloads`, `Pictures` and `Documents`.

The website is in `docs`. Its demo uses the real app screens, so after changing `frontend`, copy them over:

```bash
cp frontend/app.js frontend/style.css docs/demo/
```

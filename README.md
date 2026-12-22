# Tidy Downloads

A free app for Mac and Windows that shows your Downloads in folders by type, moves files where you want them (by itself, if you like), clears out what you no longer need, and does everyday PDF jobs without uploading anything.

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
- Clean up lists extra copies, installers (`.dmg`, `.pkg`, `.msi`, and `.exe` files with "setup" or "install" in the name) that have been there for two weeks, and files over 100 MB that nobody changed for three months. Those big files are never ticked for you.
- Folders inside Downloads can be moved and deleted whole. Hidden files and unfinished downloads are not shown.
- The app goes online only to ask GitHub, once each time it opens, whether there is a newer version.

## Automatic tidying

Choose a folder for a type of file once, and new downloads of that type move there by themselves.

- Only files that arrive after you choose are moved. What was already in Downloads stays, also after you rename or edit it.
- A new file first stays in Downloads for 5 minutes (or 1 minute, 1 hour, 1 day), and it moves only when it has stopped changing. Unfinished downloads and empty files are left alone.
- Nothing is deleted or replaced. If the name is taken, the file gets a number. If the very same file is already there, the new one stays in Downloads.
- If the folder is missing, for example on a USB drive, files wait in Downloads until it is back.
- Every move is listed, and Undo works after you close the app too. A file you bring back is not moved again.
- To keep working when the window is closed, the app starts a small background copy of itself when you log in. It exists only while you have chosen a folder, and you can switch it off on the same page.

To remove the app on Windows, switch that off first, then delete the file. On a Mac, move the app to the Trash. The background copy notices and removes itself.

## PDF tools

Photos to one PDF, join PDFs, take pages out, save pages as pictures, and make a PDF smaller.

- Everything happens on your computer and works without internet.
- The originals are never changed. The result is a new file in Downloads that never replaces another one.
- After joining PDFs or taking pages out, the app compares every page of the new PDF with the original. If a page looks different, nothing is saved.
- Making a PDF smaller lowers the detail of its pictures to what is still sharp on paper (150 dots per inch). Text stays text. If it can't save at least a tenth, it says so and leaves it.
- PDFs with a password, and PDFs whose owner doesn't allow it, are refused.
- A digital signature doesn't count in the new file. The app says so when there is one.
- iPhone photos (HEIC) work on a Mac, not on Windows.

## Build it yourself

You need Go 1.27 and [Wails 2](https://wails.io).

```bash
wails build
```

Run the tests with `go test ./...`. To try the app on sample files, set `TIDY_TEST_HOME` to a folder that contains its own `Downloads`, `Pictures` and `Documents`.

The website is in `docs`. Its demo uses the real app screens, so after changing `frontend`, copy them over:

```bash
cp frontend/app.js frontend/pdf.js frontend/style.css docs/demo/
```

## Made with

[Wails](https://wails.io), [PDFium](https://pdfium.googlesource.com/pdfium/) through [go-pdfium](https://github.com/klippa-app/go-pdfium), [pdfcpu](https://github.com/pdfcpu/pdfcpu) and other free libraries. Their licenses are in [THIRD-PARTY-LICENSES.txt](THIRD-PARTY-LICENSES.txt).

# Spotter

A free app for Mac, Windows and Linux that finds any file by name, shows what is new, sorts your Downloads into folders by type, moves files where you want them (by itself, if you like), clears out what you no longer need, and does everyday PDF jobs without uploading anything.

It used to be called Tidy Downloads.

**Get it:** https://praveenchourasia01.github.io/Spotter/

Use the [installation guide](https://praveenchourasia01.github.io/Spotter/#open). Choose macOS 13+ (Intel or Apple silicon), Windows 10/11 x64 or Linux x64 (Ubuntu 22.04+ or Debian 12+). Avoid GitHub's source code archives. If an older copy cannot find updates, download the current version manually.

Before upgrading, switch off background sorting and quit. Keep your settings. If switching from a portable copy, remove its shortcut after the new app opens, then enable sorting again. On Windows, use Installed apps for Setup or delete only the portable EXE. On Linux, use the software manager for the DEB.

## Finding files

- The search looks at the names of files and folders in Downloads, Pictures, Documents, Desktop, Movies (Videos on Windows and Linux), Music and every folder you add. It doesn't look inside files.
- Capitals and accents don't matter: `resume` finds `Résumé.docx`. With several words, a file is found if the words are in its name or in the names of its folders, and at least one is in its own name.
- The first page shows the files that arrived or changed last, from all those folders. A subfolder can show at most 8 there, so a big unzipped folder doesn't hide the rest.
- On a Mac, Documents and Desktop are searched only after you say so. Until then the app says that they are not included.
- Hidden files, what is inside apps, and the Photos, Music and iMovie libraries are not shown, because other apps look after them.
- Double-click opens a file in its usual app, or goes into a folder. The eye shows a preview. Right-click has the rest, and F2 renames.
- Up to 400,000 files are searched. The list is kept in memory only, never saved or sent anywhere.

## How it behaves

- Virtual folders (Images, PDFs, Documents and so on) exist only inside the app.
- Moving a file takes it out of the folder it was in. Undo puts it back, until you close the app. The same goes for a new name.
- A move never replaces another file. If the name is taken, the file gets a number. If the very same file is already there, the one you move goes to the Trash.
- Moving to another drive makes a copy there, then puts the original in the Trash.
- Delete moves files to the Trash or Recycle Bin.
- Duplicates are files with the same name and exactly the same content. `photo.png` and `photo (1).png` count as the same name. Only files directly in Downloads are compared, so files used by other apps are never suggested.
- Clean up lists extra copies, installers (`.dmg`, `.pkg`, `.msi`, and `.exe` files with "setup" or "install" in the name) that have been there for two weeks, and files over 100 MB that nobody changed for three months. Those big files are never ticked for you.
- Folders can be moved and deleted whole, except the ones in the sidebar. Taking a folder off the sidebar leaves the folder and its files alone. Hidden files and unfinished downloads are not shown.
- The app goes online only to ask GitHub, once each time it opens, whether there is a newer version.

## Automatic tidying

Choose a folder for a type of file once, and new downloads of that type move there by themselves. This happens only in Downloads, never in your other folders.

- Only files that arrive after you choose are moved. What was already in Downloads stays, also after you rename or edit it.
- A new file first stays in Downloads for 5 minutes (or 1 minute, 1 hour, 1 day), and it moves only when it has stopped changing. Unfinished downloads and empty files are left alone.
- Nothing is deleted or replaced. If the name is taken, the file gets a number. If the very same file is already there, the new one stays in Downloads.
- If the folder is missing, for example on a USB drive, files wait in Downloads until it is back.
- Every move is listed, and Undo works after you close the app too. A file you bring back is not moved again.
- To keep working when the window is closed, the app starts a small background copy of itself when you log in. It exists only while you have chosen a folder, and you can switch it off on the same page.

For portable Windows copies, switch that off first, then delete the file. On a Mac, move the app to the Trash. Only for the legacy Linux script install, use the line below. The background copy notices and removes itself.

```bash
rm ~/.local/bin/spotter ~/.local/share/applications/spotter.desktop ~/.local/share/icons/hicolor/512x512/apps/spotter.png
```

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

On Linux you also need the GTK 3 and WebKitGTK 4.1 development packages, and `wails build -tags webkit2_41`.

Run the tests with `go test ./...`. To try the app on sample files, set `TIDY_TEST_HOME` to a folder that contains its own `Downloads`, `Pictures` and `Documents`.

The website is in `docs`. Its demo uses the real app screens, so after changing `frontend`, copy them over:

```bash
cp frontend/app.js frontend/find.js frontend/pdf.js frontend/style.css docs/demo/
```

## Made with

[Wails](https://wails.io), [PDFium](https://pdfium.googlesource.com/pdfium/) through [go-pdfium](https://github.com/klippa-app/go-pdfium), [pdfcpu](https://github.com/pdfcpu/pdfcpu) and other free libraries. Their licenses are in [THIRD-PARTY-LICENSES.txt](THIRD-PARTY-LICENSES.txt).

#!/bin/bash
set -euo pipefail

work=""
fresh=""
trap '[ -z "$work" ] || rm -rf "$work"; [ -z "$fresh" ] || rm -rf "$fresh"' EXIT

stop() {
  echo "$1" >&2
  exit 1
}

ours() {
  [ "$(defaults read "$1/Contents/Info" CFBundleIdentifier 2>/dev/null)" = io.github.praveenchourasia01.tidy-downloads ]
}

main() {
  [ "$(uname -s)" = Darwin ] || stop "This installer is only for Mac."
  [ "$(sw_vers -productVersion | cut -d. -f1)" -ge 13 ] || stop "Spotter needs macOS 13 or newer."

  local folder=/Applications
  [ -w "$folder" ] || folder="$HOME/Applications"
  local app="$folder/Spotter.app"
  # Spotter used to be called Tidy Downloads. The new version takes its place.
  local old="$folder/Tidy Downloads.app"
  [ ! -e "$app" ] || ours "$app" || stop "Another app called Spotter is already in $folder. Nothing was changed."
  # The part that tidies in the background may keep running. The new version replaces it.
  for each in "$app" "$old"; do
    ! pgrep -fl "$each/Contents/MacOS/" | grep -qv -- " --background$" || stop "$(basename "$each" .app) is open. Quit it, then run this again."
  done

  work="$(mktemp -d)"
  echo "Downloading Spotter..."
  curl -fL --progress-bar "https://github.com/PRAVEENCHOURASIA01/tidy-downloads/releases/latest/download/Spotter-Mac.zip" -o "$work/app.zip" || stop "The download failed. Check your internet connection, then try again."
  ditto -x -k "$work/app.zip" "$work"
  codesign --verify --deep --strict "$work/Spotter.app" || stop "The download is damaged. Please try again."

  mkdir -p "$folder"
  # Copy the new version next to the old one first, so a full disk can't leave you without the app.
  fresh="$folder/.Spotter.new"
  rm -rf "$fresh"
  ditto "$work/Spotter.app" "$fresh" || stop "The app could not be copied to $folder. Nothing was changed. Check your free space, then try again."
  rm -rf "$app"
  mv "$fresh" "$app"
  ! ours "$old" || rm -rf "$old"
  echo "Installed in $folder. Opening it now."
  echo "If your Mac asks whether Spotter may look in a folder, click Allow."
  open "$app"
}

main

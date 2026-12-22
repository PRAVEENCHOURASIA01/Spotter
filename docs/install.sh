#!/bin/bash
set -euo pipefail

work=""
fresh=""
trap '[ -z "$work" ] || rm -rf "$work"; [ -z "$fresh" ] || rm -rf "$fresh"' EXIT

stop() {
  echo "$1" >&2
  exit 1
}

main() {
  [ "$(uname -s)" = Darwin ] || stop "This installer is only for Mac."
  [ "$(sw_vers -productVersion | cut -d. -f1)" -ge 13 ] || stop "Tidy Downloads needs macOS 13 or newer."

  local folder=/Applications
  [ -w "$folder" ] || folder="$HOME/Applications"
  local app="$folder/Tidy Downloads.app"
  # The part that tidies in the background may keep running. The new version replaces it.
  ! pgrep -fl "$app/Contents/MacOS/" | grep -qv -- " --background$" || stop "Tidy Downloads is open. Quit it, then run this again."

  work="$(mktemp -d)"
  echo "Downloading Tidy Downloads..."
  curl -fL --progress-bar "https://github.com/PRAVEENCHOURASIA01/tidy-downloads/releases/latest/download/Tidy-Downloads-Mac.zip" -o "$work/app.zip" || stop "The download failed. Check your internet connection, then try again."
  ditto -x -k "$work/app.zip" "$work"
  codesign --verify --deep --strict "$work/Tidy Downloads.app" || stop "The download is damaged. Please try again."

  mkdir -p "$folder"
  # Copy the new version next to the old one first, so a full disk can't leave you without the app.
  fresh="$folder/.Tidy Downloads.new"
  rm -rf "$fresh"
  ditto "$work/Tidy Downloads.app" "$fresh" || stop "The app could not be copied to $folder. Nothing was changed. Check your free space, then try again."
  rm -rf "$app"
  mv "$fresh" "$app"
  echo "Installed in $folder. Opening it now."
  echo "If your Mac asks about your Downloads folder, click Allow."
  open "$app"
}

main

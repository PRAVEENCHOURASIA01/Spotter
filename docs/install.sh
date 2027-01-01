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

fetch_asset() {
  local from="https://github.com/PRAVEENCHOURASIA01/Spotter/releases/latest/download/$1"
  echo "Downloading Spotter..."
  # Many Linux systems come with only one of these.
  if command -v curl >/dev/null; then
    curl -fL --progress-bar "$from" -o "$2"
  else
    wget -q "$from" -O "$2"
  fi || stop "The download failed. Check your internet connection, then try again."
}

download() {
  local expected actual
  fetch_asset SHA256SUMS "$work/checksums"
  fetch_asset "$1" "$2"
  expected="$(awk -v name="$1" '$2 == name {print $1}' "$work/checksums")"
  if command -v sha256sum >/dev/null; then actual="$(sha256sum "$2")"; else actual="$(shasum -a 256 "$2")"; fi
  [ "${actual%% *}" = "$expected" ] || stop "Download verification failed. Please try again."
}

mac() {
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
  download Spotter-Mac.zip "$work/app.zip"
  ditto -x -k "$work/app.zip" "$work"
  codesign --verify --deep --strict "$work/Spotter.app" || stop "The download is damaged. Please try again."

  mkdir -p "$folder"
  # Copy the new version next to the old one first, so a full disk can't leave you without the app.
  local stage backup
  stage="$(mktemp -d "$folder/.spotter.XXXXXX")"
  backup="$stage/previous.app"
  fresh="$stage/Spotter.app"
  ditto "$work/Spotter.app" "$fresh" || stop "Could not copy Spotter."
  codesign --verify --deep --strict "$fresh" || stop "Could not verify the staged copy."
  if [ -e "$app" ]; then mv "$app" "$backup"; fi
  if ! mv "$fresh" "$app" || ! open "$app"; then
    if [ -e "$app" ]; then mv "$app" "$stage/failed.app"; fi
    if [ -e "$backup" ]; then mv "$backup" "$app"; fi
    stop "Spotter could not start. Check Privacy & Security and use the DMG."
  fi
  if ours "$backup"; then rm -rf "$backup"; fi
  rmdir "$stage" 2>/dev/null || true
  echo "Installed in $folder. Allow only the folders you choose."

}

# Prints what this computer lacks to run the program, if anything.
missing() {
  LC_ALL=C ldd "$1" 2>&1 | grep "not found" || true
}

linux() {
  [ "$(uname -m)" = x86_64 ] || stop "Spotter needs a 64-bit Intel or AMD processor. This computer has $(uname -m)."
  [ "$(id -u)" != 0 ] || stop "Run this without sudo. Spotter is installed only for you."

  local program="$HOME/.local/bin/spotter"
  local share="${XDG_DATA_HOME:-$HOME/.local/share}"
  [ ! -e "$program" ] || grep -qa PRAVEENCHOURASIA01/tidy-downloads "$program" || stop "Another program called spotter is already in $HOME/.local/bin. Nothing was changed."
  # The part that tidies in the background may keep running. The new version replaces it.
  local each
  for each in $(pgrep -u "$(id -u)" -x spotter || true); do
    [ "$(readlink "/proc/$each/exe")" != "$program" ] || tr '\0' ' ' <"/proc/$each/cmdline" | grep -q -- "--background" || stop "Spotter is open. Quit it, then run this again."
  done

  work="$(mktemp -d)"
  download Spotter-Linux.tar.gz "$work/app.tar.gz"
  tar -xzf "$work/app.tar.gz" -C "$work" || stop "The download is damaged. Please try again."

  if missing "$work/spotter" | grep -qE "webkit2gtk|javascriptcoregtk|libgtk-3"; then
    local add
    if command -v apt-get >/dev/null; then add="apt-get install -y libwebkit2gtk-4.1-0 libgtk-3-0"
    elif command -v dnf >/dev/null; then add="dnf install -y webkit2gtk4.1 gtk3"
    elif command -v pacman >/dev/null; then add="pacman -S --needed --noconfirm webkit2gtk-4.1 gtk3"
    elif command -v zypper >/dev/null; then add="zypper --non-interactive install libwebkit2gtk-4_1-0 libgtk-3-0"
    else stop "Spotter needs WebKitGTK 4.1 to show its window. Install it with your system's package manager, then run this again."
    fi
    echo "Spotter needs WebKitGTK to show its window. Installing it with this command, which may ask for your password:"
    echo "  sudo $add"
    sudo $add </dev/null || stop "It could not be installed. Update your system, then run this again."
  fi
  local lacks
  lacks="$(missing "$work/spotter")"
  [ -z "$lacks" ] || stop "Spotter can't run on this version of Linux. It needs Ubuntu 22.04, Debian 12, or another system from 2022 or later. What is missing:
$lacks"

  mkdir -p "$HOME/.local/bin" "$share/applications" "$share/icons/hicolor/512x512/apps"
  # Copy the new version next to the old one first, so a full disk can't leave you without the app.
  fresh="$(mktemp "$HOME/.local/bin/.spotter.XXXXXX")"
  cp "$work/spotter" "$fresh" && chmod 755 "$fresh" || stop "The app could not be copied to $HOME/.local/bin. Nothing was changed. Check your free space, then try again."
  mv -f "$fresh" "$program"
  cp "$work/spotter.png" "$share/icons/hicolor/512x512/apps/spotter.png"
  cat >"$share/applications/spotter.desktop" <<END
[Desktop Entry]
Type=Application
Name=Spotter
Comment=Find any file and keep your folders tidy
Exec="$program"
Icon=spotter
Categories=Utility;FileTools;
Keywords=files;search;downloads;folders;pdf;
StartupWMClass=spotter
END
  ! command -v update-desktop-database >/dev/null || update-desktop-database -q "$share/applications" || true

  echo "Installed. From now on, Spotter is in your apps menu."
  if [ -n "${WAYLAND_DISPLAY:-}${DISPLAY:-}" ]; then
    echo "Opening it now."
    setsid "$program" </dev/null >/dev/null 2>&1 &
  fi
}

case "$(uname -s)" in
  Darwin) mac ;;
  Linux) linux ;;
  *) stop "This installer is for Mac and Linux. On Windows, use the download on the website." ;;
esac

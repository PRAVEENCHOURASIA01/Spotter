#!/bin/bash
# Installs the app on this computer with the script from the website and uses it like a person would. Only for a computer that is thrown away afterwards.
set -euo pipefail
[ -n "${CI:-}" ] || { echo "This changes the real Downloads folder, so it only runs on the build computer." >&2; exit 1; }

program="$HOME/.local/bin/spotter"
startup="$HOME/.config/autostart/spotter-background.desktop"

wait_for() {
  local what="$1" i
  shift
  for i in $(seq 200); do
    if "$@" >/dev/null 2>&1; then echo "ok: $what"; return; fi
    sleep .5
  done
  echo "gave up waiting for: $what" >&2
  pgrep -a spotter >&2 || true
  tail -20 app.log >&2 || true
  exit 1
}
gone() { ! "$@"; }
window() { wmctrl -lx | grep -qi spotter; }
helper() { pgrep -f "^$program --background"; }
install_app() { sed "s|https://github.com/.*/download/|file://$PWD/out/|" docs/install.sh | bash; }
moved() {
  echo "$1" >"$HOME/Downloads/$1.pdf"
  wait_for "$1.pdf moved by itself" test -e "$HOME/Documents/$1.pdf"
  [ ! -e "$HOME/Downloads/$1.pdf" ]
}

if [ "${1:-}" != inside ]; then
  sudo apt-get update -q
  sudo apt-get install -qy --no-install-recommends xvfb openbox wmctrl imagemagick dbus-x11 libgtk-3-bin desktop-file-utils
  mkdir -p "$HOME/Downloads" "$HOME/Documents" "$HOME/Pictures" "$HOME/.config/spotter"
  cp build/linux/spotter.png "$HOME/Downloads/photo.png"
  echo sample >"$HOME/Downloads/letter.docx"
  echo "{\"rules\":{\"pdf\":\"$HOME/Documents\"},\"wait\":0,\"background\":true}" >"$HOME/.config/spotter/settings.json"
  (cd out && sha256sum Spotter-Linux.tar.gz > SHA256SUMS)
  install_app
  exec dbus-run-session -- xvfb-run -a -s "-screen 0 1280x860x24" "$0" inside
fi

openbox &
desktop-file-validate "$HOME/.local/share/applications/spotter.desktop"
gtk-launch spotter >app.log 2>&1
wait_for "the window" window
wait_for "the background helper" helper
desktop-file-validate "$startup"
sleep 5
import -window root linux.png
moved with-window

# A second start shows the window that is already there.
"$program" || true
[ "$(wmctrl -lx | grep -ci spotter)" = 1 ]
! install_app || { echo "It was replaced while it was open" >&2; exit 1; }

wmctrl -xc spotter
wait_for "the window to close" gone window
moved after-closing

install_app
wait_for "the window after installing again" window
wait_for "the new helper" helper
wmctrl -xc spotter
wait_for "the window to close again" gone window

pkill -f "^$program --background"
wait_for "the helper to stop" gone helper
eval "$(sed -n 's/^Exec=//p' "$startup") &"
moved after-logging-in

rm "$program"
wait_for "the helper to notice that the app is gone" gone helper
[ ! -e "$startup" ]
echo "ok: nothing left running"

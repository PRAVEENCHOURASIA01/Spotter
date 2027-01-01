#!/bin/bash
# On Ubuntu after the existing Wails Linux build and tar creation.
set -euo pipefail
version=$(node -p 'require("./wails.json").info.productVersion')
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
root=$(mktemp -d)
install -Dm755 build/bin/spotter "$root/usr/bin/spotter"
install -Dm644 build/bin/spotter.png "$root/usr/share/icons/hicolor/512x512/apps/spotter.png"
mkdir -p "$root/DEBIAN" "$root/usr/share/applications" out
cat > "$root/DEBIAN/control" <<EOF
Package: spotter
Version: $version
Architecture: amd64
Maintainer: PRAVEENCHOURASIA01 <PRAVEENCHOURASIA01@users.noreply.github.com>
Depends: libwebkit2gtk-4.1-0, libgtk-3-0 | libgtk-3-0t64, libc6 (>= 2.34)
Description: Find files, sort downloads and work with PDFs locally
EOF
cat > "$root/usr/share/applications/spotter.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=Spotter
Exec=/usr/bin/spotter
Icon=spotter
Categories=Utility;FileTools;
StartupWMClass=spotter
EOF
desktop-file-validate "$root/usr/share/applications/spotter.desktop"
for f in LICENSE THIRD-PARTY-LICENSES.txt;do
 install -Dm644 "$f" "$root/usr/share/doc/spotter/$f"
done
dpkg-deb --root-owner-group --build "$root" out/Spotter-Linux-amd64.deb
dpkg-deb --info out/Spotter-Linux-amd64.deb

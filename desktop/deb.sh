#!/usr/bin/env bash
# Package the verified portable app image, including its private runtime.
set -euo pipefail
src=${1:?Pass the extracted PymGrid Ubuntu directory}
arch=$(dpkg --print-architecture)
case "$arch" in amd64|arm64) ;; *) exit 1 ;; esac
version=$(sed 's/^v//' docs/desktop-version)
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
mkdir -p "$root"/{DEBIAN,opt,usr/bin,usr/share/{applications,doc/pymgrid,icons/hicolor/32x32/apps}} dist
cp -a "$src/PymGrid" "$root/opt/pymgrid"
install -m644 "$src/LICENSE" "$root/usr/share/doc/pymgrid/copyright"
install -m644 "$src/GO-LICENSE.txt" "$src/desktop.md" "$root/usr/share/doc/pymgrid/"
install -m644 "$src/PymGrid/lib/PymGrid.png" "$root/usr/share/icons/hicolor/32x32/apps/pymgrid.png"
cat >"$root/usr/bin/pymgrid" <<'SCRIPT'
#!/bin/sh
exec /opt/pymgrid/bin/PymGrid "$@"
SCRIPT
chmod 755 "$root/usr/bin/pymgrid"
cat >"$root/usr/share/applications/pymgrid.desktop" <<'ENTRY'
[Desktop Entry]
Type=Application
Name=PymGrid
Comment=Resize images and monitor PymGrid cluster jobs
Exec=/usr/bin/pymgrid
Icon=pymgrid
Terminal=false
Categories=Graphics;RasterGraphics;
Keywords=Resize;Images;Cluster;
ENTRY
desktop-file-validate "$root/usr/share/applications/pymgrid.desktop"
chmod -R go-w "$root/opt"
chmod 755 "$root" "$root/DEBIAN"
cat >"$root/DEBIAN/control" <<CONTROL
Package: pymgrid
Version: $version
Section: graphics
Priority: optional
Architecture: $arch
Maintainer: Ghana Payeng <ghanapayeng@users.noreply.github.com>
Homepage: https://github.com/ghanapayeng/PymGrid
Installed-Size: $(du -sk "$root/opt" | cut -f1)
Depends: libc6, libgcc-s1, libstdc++6, libx11-6, libxext6, libxi6, libxrender1, libxtst6, libfreetype6, libfontconfig1, fonts-dejavu-core, zlib1g
Description: PymGrid native image processing and cluster dashboard
 Resize image batches locally or submit jobs to a PymGrid controller.
 Includes its own private desktop runtime.
CONTROL
dpkg-deb --root-owner-group -Zxz -z2 --build "$root" "dist/pymgrid_${version}_${arch}.deb"

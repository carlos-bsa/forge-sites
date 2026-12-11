#!/bin/sh
# Builds SiteMan into dist/: the Linux CLI+daemon for WSL, and the Windows app
# and helper. The Windows app needs cgo: apt install gcc-mingw-w64-x86-64.
set -eu
cd "$(dirname "$0")"
mkdir -p dist
# The .exe icon: assets/siteman.ico compiled into a resource Go links in.
(cd assets && x86_64-w64-mingw32-windres -O coff -F pe-x86-64 -i siteman.rc -o ../cmd/siteman-app/rsrc_windows_amd64.syso)
go build -trimpath -ldflags "-s -w" -o dist/siteman ./cmd/siteman
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/siteman-helper.exe ./cmd/siteman-helper
CGO_ENABLED=1 CC=x86_64-w64-mingw32-gcc GOOS=windows GOARCH=amd64 \
  go build -trimpath -ldflags "-H=windowsgui -s -w" -o dist/SiteMan.exe ./cmd/siteman-app
(cd dist && rm -f SiteMan-windows.zip && zip -q SiteMan-windows.zip SiteMan.exe siteman-helper.exe siteman)
# The installer (needs NSIS: apt install nsis). Zipped too: some people can't
# download a bare .exe.
if command -v makensis >/dev/null; then
  v=$(sed -n 's/^const Version = "\(.*\)"/\1/p' internal/api/api.go)
  (cd installer && makensis -V2 -DVERSION="$v" -DDIST=../dist -DOUT=../dist/SiteMan-Setup.exe siteman.nsi)
  (cd dist && rm -f SiteMan-Setup.zip && zip -q SiteMan-Setup.zip SiteMan-Setup.exe)
  echo "dist/SiteMan-Setup.exe (and SiteMan-Setup.zip): the installer"
fi
echo "dist/SiteMan-windows.zip: unzip on Windows and open SiteMan.exe (it installs dist/siteman into WSL)"

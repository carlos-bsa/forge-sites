#!/bin/sh
# Builds SiteMan into dist/: the Linux CLI+daemon for WSL, and the Windows app
# and helper. The Windows app needs cgo: apt install gcc-mingw-w64-x86-64.
set -eu
cd "$(dirname "$0")"
mkdir -p dist
go build -trimpath -ldflags "-s -w" -o dist/siteman ./cmd/siteman
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/siteman-helper.exe ./cmd/siteman-helper
CGO_ENABLED=1 CC=x86_64-w64-mingw32-gcc GOOS=windows GOARCH=amd64 \
  go build -trimpath -ldflags "-H=windowsgui -s -w" -o dist/SiteMan.exe ./cmd/siteman-app
(cd dist && rm -f SiteMan-windows.zip && zip -q SiteMan-windows.zip SiteMan.exe siteman-helper.exe)
echo "dist/siteman (copy to ~/.local/bin in WSL), dist/SiteMan-windows.zip (unzip anywhere on Windows)"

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
  go build -trimpath -ldflags "-H=windowsgui -s -w -X main.updateURL=${SITEMAN_UPDATE_URL:-} -X main.updateToken=${SITEMAN_UPDATE_TOKEN:-}" -o dist/SiteMan.exe ./cmd/siteman-app
(cd dist && rm -f SiteMan-windows.zip && zip -q SiteMan-windows.zip SiteMan.exe siteman-helper.exe siteman)
# latest.json goes next to the zip wherever releases are published.
version=$(sed -n 's/^const Version = "\(.*\)"/\1/p' internal/api/api.go)
cp dist/SiteMan-windows.zip "dist/SiteMan-windows-$version.zip"
sum=$(sha256sum dist/SiteMan-windows.zip | cut -d' ' -f1)
printf '{"version":"%s","url":"SiteMan-windows-%s.zip","sha256":"%s","notes":"%s"}\n' "$version" "$version" "$sum" "${SITEMAN_NOTES:-}" > dist/latest.json
echo "dist/SiteMan-windows.zip: unzip on Windows and open SiteMan.exe (it installs dist/siteman into WSL)"

#!/bin/sh
# Builds ForgeSites into dist/: the Linux CLI+daemon for WSL, and the Windows
# app and helper. The Windows app needs cgo: apt install gcc-mingw-w64-x86-64.
set -eu
cd "$(dirname "$0")"
mkdir -p dist
# The .exe icon: assets/forgesites.ico compiled into a resource Go links in.
# Also the version details Windows shows (Task Manager, Properties).
ver=$(sed -n 's/^const Version = "\(.*\)"/\1/p' internal/api/api.go)
(cd assets && x86_64-w64-mingw32-windres -O coff -F pe-x86-64 -DVER_NUM="$(echo "$ver" | tr . ,),0" -DVER_STR="\\\"$ver\\\"" -i forgesites.rc -o ../cmd/forgesites-app/rsrc_windows_amd64.syso)
go build -trimpath -ldflags "-s -w" -o dist/forgesites ./cmd/forgesites
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/forgesites-helper.exe ./cmd/forgesites-helper
CGO_ENABLED=1 CC=x86_64-w64-mingw32-gcc GOOS=windows GOARCH=amd64 \
  go build -trimpath -ldflags "-H=windowsgui -s -w -X main.updateRepo=${FORGESITES_UPDATE_REPO:-} -X main.updateToken=${FORGESITES_UPDATE_TOKEN:-}" -o dist/ForgeSites.exe ./cmd/forgesites-app
(cd dist && rm -f ForgeSites-windows.zip && zip -q ForgeSites-windows.zip ForgeSites.exe forgesites-helper.exe forgesites)
# The installer (needs NSIS: apt install nsis). Zipped too: some people can't
# download a bare .exe.
if command -v makensis >/dev/null; then
  v=$(sed -n 's/^const Version = "\(.*\)"/\1/p' internal/api/api.go)
  (cd installer && makensis -V2 -DVERSION="$v" -DDIST=../dist -DOUT=../dist/ForgeSites-Setup.exe forgesites.nsi)
  (cd dist && rm -f ForgeSites-Setup.zip && zip -q ForgeSites-Setup.zip ForgeSites-Setup.exe)
  echo "dist/ForgeSites-Setup.exe (and ForgeSites-Setup.zip): the installer"
fi
echo "dist/ForgeSites-windows.zip: unzip on Windows and open ForgeSites.exe (it installs dist/forgesites into WSL)"
# Versioned names and their checksums (the app's updater checks SHA256SUMS.txt).
# SiteMan-* copies are for the updater of SiteMan 0.20.1 and older, which only
# looks for those names: its installer upgrades to ForgeSites, its portable
# zip keeps the SiteMan.exe name it expects.
v=$(sed -n 's/^const Version = "\(.*\)"/\1/p' internal/api/api.go)
(cd dist && cp ForgeSites-windows.zip "ForgeSites-windows-$v.zip" &&
  rm -rf legacy && mkdir legacy && cp ForgeSites.exe legacy/SiteMan.exe && cp forgesites-helper.exe forgesites legacy/ &&
  (cd legacy && rm -f "../SiteMan-windows-$v.zip" && zip -q "../SiteMan-windows-$v.zip" SiteMan.exe forgesites-helper.exe forgesites) && rm -rf legacy &&
  { [ ! -f ForgeSites-Setup.exe ] || { cp ForgeSites-Setup.exe "ForgeSites-Setup-$v.exe" && cp ForgeSites-Setup.zip "ForgeSites-Setup-$v.zip" && cp ForgeSites-Setup.exe "SiteMan-Setup-$v.exe"; }; } &&
  sha256sum ForgeSites-*-"$v".* SiteMan-*-"$v".* > SHA256SUMS.txt)

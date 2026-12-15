; ForgeSites installer (NSIS). Built by build.sh / the Release workflow:
;   makensis -DVERSION=0.21.0 -DDIST=../dist -DOUT=../dist/ForgeSites-Setup-0.21.0.exe installer/forgesites.nsi
; Per user: no admin prompt, installs to %LOCALAPPDATA%\Programs\ForgeSites.
; Installing a newer version over an older one upgrades it in place. The app
; was called SiteMan up to 0.20.1 (0.21.0 renamed the app, still in SiteMan's
; folder): an install from then moves here, its folder, shortcuts and Apps
; entry (Uninstall\SiteMan) are removed.
; Unsigned for now (Windows SmartScreen says "unknown publisher").

Unicode true
!include "MUI2.nsh"
!include "FileFunc.nsh"
!include "Sections.nsh"
!include "LogicLib.nsh"

!ifndef VERSION
  !define VERSION "0.0.0"
!endif
!ifndef DIST
  !define DIST "..\dist"
!endif
!ifndef OUT
  !define OUT "${DIST}\ForgeSites-Setup-${VERSION}.exe"
!endif

!define APP "ForgeSites"
!define PUBLISHER "Blacksmith Agency"
!define UNINST "Software\Microsoft\Windows\CurrentVersion\Uninstall\ForgeSites"
!define OLDUNINST "Software\Microsoft\Windows\CurrentVersion\Uninstall\SiteMan"

Name "${APP} ${VERSION}"
OutFile "${OUT}"
InstallDir "$LOCALAPPDATA\Programs\ForgeSites"
InstallDirRegKey HKCU "${UNINST}" "InstallLocation"
RequestExecutionLevel user
SetCompressor /SOLID lzma
BrandingText "${APP} ${VERSION}"

VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${APP}"
VIAddVersionKey "CompanyName" "${PUBLISHER}"
VIAddVersionKey "FileDescription" "${APP} installer"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "${PUBLISHER}"

!define MUI_ICON "..\assets\forgesites.ico"
!define MUI_UNICON "..\assets\forgesites.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\ForgeSites.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Open ForgeSites"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

; A running app would lock its file (SiteMan.exe before the rebrand).
; Closing the app stops nothing in WSL, so this is safe.
!macro CloseApp
  nsExec::Exec 'taskkill /IM ForgeSites.exe /IM SiteMan.exe'
  Sleep 1500
  nsExec::Exec 'taskkill /F /IM ForgeSites.exe /IM SiteMan.exe'
  Sleep 500
!macroend

Var HadDesktop

Section "ForgeSites" SecApp
  SectionIn RO
  !insertmacro CloseApp
  SetOutPath "$INSTDIR"
  ; Left from SiteMan (0.21.0 and older): its folder and Apps entry.
  ReadRegStr $1 HKCU "${OLDUNINST}" "InstallLocation"
  ${If} $1 != ""
  ${AndIf} $1 != $INSTDIR
    Delete "$1\SiteMan.exe"
    Delete "$1\ForgeSites.exe"
    Delete "$1\siteman-helper.exe"
    Delete "$1\siteman"
    Delete "$1\uninstall.exe"
    RMDir "$1"
  ${EndIf}
  DeleteRegKey HKCU "${OLDUNINST}"
  Delete "$INSTDIR\SiteMan.exe"
  Delete "$INSTDIR\siteman-helper.exe"
  Delete "$INSTDIR\siteman"
  Delete "$SMPROGRAMS\SiteMan.lnk"
  Delete "$DESKTOP\SiteMan.lnk"
  File "${DIST}\ForgeSites.exe"
  File "${DIST}\forgesites-helper.exe"
  File "${DIST}\forgesites"
  WriteUninstaller "$INSTDIR\uninstall.exe"

  CreateShortcut "$SMPROGRAMS\ForgeSites.lnk" "$INSTDIR\ForgeSites.exe"

  WriteRegStr HKCU "${UNINST}" "DisplayName" "${APP}"
  WriteRegStr HKCU "${UNINST}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINST}" "Publisher" "${PUBLISHER}"
  WriteRegStr HKCU "${UNINST}" "DisplayIcon" "$INSTDIR\ForgeSites.exe"
  WriteRegStr HKCU "${UNINST}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINST}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNINST}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINST}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINST}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKCU "${UNINST}" "EstimatedSize" "$0"
SectionEnd

Section "Desktop shortcut" SecDesktop
  CreateShortcut "$DESKTOP\ForgeSites.lnk" "$INSTDIR\ForgeSites.exe"
SectionEnd

; Silent install (the app's own updater runs "Setup.exe /S /RELAUNCH"): keep
; the desktop shortcut only if there already is one (a SiteMan one counts),
; and open ForgeSites again when done.
Function .onInit
  StrCpy $HadDesktop "0"
  ${If} ${FileExists} "$DESKTOP\ForgeSites.lnk"
  ${OrIf} ${FileExists} "$DESKTOP\SiteMan.lnk"
    StrCpy $HadDesktop "1"
  ${EndIf}
  ${If} ${Silent}
  ${AndIf} $HadDesktop == "0"
    !insertmacro UnselectSection ${SecDesktop}
  ${EndIf}
FunctionEnd

Function .onInstSuccess
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "/RELAUNCH" $1
  ${IfNot} ${Errors}
    Exec '"$INSTDIR\ForgeSites.exe"'
  ${EndIf}
FunctionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecApp} "The ForgeSites app. It installs ForgeSites into WSL by itself when it opens."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecDesktop} "A ForgeSites icon on the desktop."
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Section "Uninstall"
  ; The app's own Uninstall removes ForgeSites from WSL, the .test names and its
  ; HTTPS certificate. Site folders and databases are never touched.
  IfSilent files
  MessageBox MB_YESNO|MB_ICONQUESTION "Also remove ForgeSites from WSL (its service, the .test names and its HTTPS certificate)?$\n$\nYour site folders are never touched. Choose No to keep it in WSL, for example before reinstalling." IDNO files
  !insertmacro CloseApp
  ExecWait '"$INSTDIR\ForgeSites.exe" --uninstall'
files:
  !insertmacro CloseApp
  Delete "$INSTDIR\ForgeSites.exe"
  Delete "$INSTDIR\SiteMan.exe"
  Delete "$INSTDIR\siteman-helper.exe"
  Delete "$INSTDIR\siteman"
  Delete "$INSTDIR\forgesites-helper.exe"
  Delete "$INSTDIR\forgesites"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\ForgeSites.lnk"
  Delete "$DESKTOP\ForgeSites.lnk"
  Delete "$SMPROGRAMS\SiteMan.lnk"
  Delete "$DESKTOP\SiteMan.lnk"
  DeleteRegKey HKCU "${UNINST}"
SectionEnd

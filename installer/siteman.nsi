; SiteMan installer (NSIS). Built by build.sh / the Release workflow:
;   makensis -DVERSION=0.10.0 -DDIST=../dist -DOUT=../dist/SiteMan-Setup-0.10.0.exe installer/siteman.nsi
; Per user: no admin prompt, installs to %LOCALAPPDATA%\Programs\SiteMan.
; Installing a newer version over an older one upgrades it in place.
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
  !define OUT "${DIST}\SiteMan-Setup-${VERSION}.exe"
!endif

!define APP "SiteMan"
!define PUBLISHER "Blacksmith Agency"
!define UNINST "Software\Microsoft\Windows\CurrentVersion\Uninstall\SiteMan"

Name "${APP} ${VERSION}"
OutFile "${OUT}"
InstallDir "$LOCALAPPDATA\Programs\SiteMan"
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

!define MUI_ICON "..\assets\siteman.ico"
!define MUI_UNICON "..\assets\siteman.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\SiteMan.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Open SiteMan"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

; A running SiteMan.exe would lock its file. Closing the app stops nothing in
; WSL, so this is safe.
!macro CloseApp
  nsExec::Exec 'taskkill /IM SiteMan.exe'
  Sleep 1500
  nsExec::Exec 'taskkill /F /IM SiteMan.exe'
  Sleep 500
!macroend

Section "SiteMan" SecApp
  SectionIn RO
  !insertmacro CloseApp
  SetOutPath "$INSTDIR"
  File "${DIST}\SiteMan.exe"
  File "${DIST}\siteman-helper.exe"
  File "${DIST}\siteman"
  WriteUninstaller "$INSTDIR\uninstall.exe"

  CreateShortcut "$SMPROGRAMS\SiteMan.lnk" "$INSTDIR\SiteMan.exe"

  WriteRegStr HKCU "${UNINST}" "DisplayName" "${APP}"
  WriteRegStr HKCU "${UNINST}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINST}" "Publisher" "${PUBLISHER}"
  WriteRegStr HKCU "${UNINST}" "DisplayIcon" "$INSTDIR\SiteMan.exe"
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
  CreateShortcut "$DESKTOP\SiteMan.lnk" "$INSTDIR\SiteMan.exe"
SectionEnd

; Silent install (the app's own updater runs "Setup.exe /S /RELAUNCH"): keep
; the desktop shortcut only if there already is one, and open SiteMan again
; when done.
Function .onInit
  ${If} ${Silent}
  ${AndIfNot} ${FileExists} "$DESKTOP\SiteMan.lnk"
    !insertmacro UnselectSection ${SecDesktop}
  ${EndIf}
FunctionEnd

Function .onInstSuccess
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "/RELAUNCH" $1
  ${IfNot} ${Errors}
    Exec '"$INSTDIR\SiteMan.exe"'
  ${EndIf}
FunctionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecApp} "The SiteMan app. It installs SiteMan into WSL by itself when it opens."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecDesktop} "A SiteMan icon on the desktop."
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Section "Uninstall"
  ; The app's own Uninstall removes SiteMan from WSL, the .test names and its
  ; HTTPS certificate. Site folders and databases are never touched.
  IfSilent files
  MessageBox MB_YESNO|MB_ICONQUESTION "Also remove SiteMan from WSL (its service, the .test names and its HTTPS certificate)?$\n$\nYour site folders are never touched. Choose No to keep it in WSL, for example before reinstalling." IDNO files
  !insertmacro CloseApp
  ExecWait '"$INSTDIR\SiteMan.exe" --uninstall'
files:
  !insertmacro CloseApp
  Delete "$INSTDIR\SiteMan.exe"
  Delete "$INSTDIR\siteman-helper.exe"
  Delete "$INSTDIR\siteman"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\SiteMan.lnk"
  Delete "$DESKTOP\SiteMan.lnk"
  DeleteRegKey HKCU "${UNINST}"
SectionEnd

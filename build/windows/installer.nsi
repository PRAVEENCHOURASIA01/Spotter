Unicode true
!include "MUI2.nsh"
!include "x64.nsh"
!include "WinVer.nsh"
!include "FileFunc.nsh"

!define UNINSTALL "Software\Microsoft\Windows\CurrentVersion\Uninstall\Spotter"
Name "Spotter"
OutFile "..\..\out\Spotter-Windows-setup.exe"
InstallDir "$LOCALAPPDATA\Programs\Spotter"
InstallDirRegKey HKCU "${UNINSTALL}" "InstallLocation"
RequestExecutionLevel user
ManifestDPIAware true
SetCompressor /SOLID lzma

VIProductVersion "${VERSION}.0"
VIFileVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "Spotter"
VIAddVersionKey "FileDescription" "Spotter Setup"
VIAddVersionKey "CompanyName" "PRAVEENCHOURASIA01"
VIAddVersionKey "LegalCopyright" "Free and open source"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "FileVersion" "${VERSION}"

!define MUI_ICON "icon.ico"
!define MUI_UNICON "icon.ico"
!define MUI_FINISHPAGE_RUN "$INSTDIR\Spotter.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Open Spotter"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

!macro CloseSpotter
  IfFileExists "$INSTDIR\Spotter.exe" 0 ready
  retry:
    ClearErrors
    FileOpen $0 "$INSTDIR\Spotter.exe" a
    IfErrors locked
    FileClose $0
    Goto ready
  locked:
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "Turn off background sorting and quit Spotter, then click Retry. Check folder permissions if this continues." /SD IDCANCEL IDRETRY retry
    SetErrorLevel 4
    Abort
  ready:
!macroend

Function .onInit
  ${IfNot} ${RunningX64}
  ${OrIfNot} ${AtLeastWin10}
    MessageBox MB_OK "Spotter needs 64-bit Windows 10 or 11." /SD IDOK
    SetErrorLevel 2
    Quit
  ${EndIf}
FunctionEnd

Section
  !insertmacro CloseSpotter
  SetRegView 64
  ; The Wails runtime checks for WebView2 at first launch.
  SetOutPath "$INSTDIR"
  File "..\bin\Spotter.exe"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortcut "$SMPROGRAMS\Spotter.lnk" "$INSTDIR\Spotter.exe"
  CreateShortcut "$DESKTOP\Spotter.lnk" "$INSTDIR\Spotter.exe"

  WriteRegStr HKCU "${UNINSTALL}" "DisplayName" "Spotter"
  WriteRegStr HKCU "${UNINSTALL}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTALL}" "DisplayIcon" "$INSTDIR\Spotter.exe"
  WriteRegStr HKCU "${UNINSTALL}" "Publisher" "PRAVEENCHOURASIA01"
  WriteRegStr HKCU "${UNINSTALL}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${UNINSTALL}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINSTALL}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  WriteRegDWORD HKCU "${UNINSTALL}" "EstimatedSize" "$0"
SectionEnd

Section "Uninstall"
  !insertmacro CloseSpotter
  SetRegView 64
  Delete "$INSTDIR\Spotter.exe"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\Spotter.lnk"
  Delete "$DESKTOP\Spotter.lnk"
  DeleteRegKey HKCU "${UNINSTALL}"
SectionEnd

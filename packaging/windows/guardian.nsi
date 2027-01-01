Unicode true

!ifndef VERSION
  !define VERSION "0.1.0-dev"
!endif
!ifndef ROOT
  !define ROOT "."
!endif
!ifndef SOURCE_EXE
  !define SOURCE_EXE "dist\guardian.exe"
!endif
!ifndef OUT_FILE
  !define OUT_FILE "dist\Guardian-Setup-${VERSION}-windows-amd64.exe"
!endif
!ifndef ICON_FILE
  !define ICON_FILE "internal\desktop\assets\icon.ico"
!endif
!ifndef ARCH
  !define ARCH "amd64"
!endif

Name "Guardian"
Caption "Guardian ${VERSION}"
OutFile "${OUT_FILE}"
InstallDir "$LOCALAPPDATA\Programs\Guardian"
InstallDirRegKey HKCU "Software\Guardian" "InstallDir"
RequestExecutionLevel user
SetCompressor /SOLID zlib

!include "MUI2.nsh"
!include "LogicLib.nsh"
!define MUI_ICON "${ICON_FILE}"
!define MUI_UNICON "${ICON_FILE}"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\guardian.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Open Guardian"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "${ROOT}\LICENSE"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"

!define WEBVIEW2_GUID "{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"
!define WEBVIEW2_URL "https://go.microsoft.com/fwlink/p/?LinkId=2124703"

Function .onInit
  ; Block installing an arm64 build on an x64 Windows PC (and vice versa).
  ReadRegStr $0 HKLM "SYSTEM\CurrentControlSet\Control\Session Manager\Environment" "PROCESSOR_ARCHITECTURE"
  ${If} "${ARCH}" == "arm64"
    ${If} $0 != "ARM64"
      IfSilent archAbortSilent
      MessageBox MB_OK|MB_ICONEXCLAMATION "This installer is for ARM64 Windows devices, but this PC uses $0. Please download the amd64 installer instead."
      archAbortSilent:
      Abort
    ${EndIf}
  ${Else}
    ${If} $0 == "ARM64"
      IfSilent archAbortSilentX64
      MessageBox MB_OK|MB_ICONEXCLAMATION "This installer is for 64-bit Intel/AMD Windows PCs, but this device uses ARM64. Please download the arm64 installer instead."
      archAbortSilentX64:
      Abort
    ${EndIf}
  ${EndIf}

  ; Warn (never block) when WebView2 Runtime is missing. Guardian also checks
  ; on startup and shows a plain-language dialog instead of crashing.
  ReadRegStr $1 HKLM "SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_GUID}" "pv"
  ${If} $1 == ""
  ${OrIf} $1 == "0.0.0.0"
    ReadRegStr $1 HKLM "SOFTWARE\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_GUID}" "pv"
  ${EndIf}
  ${If} $1 == ""
  ${OrIf} $1 == "0.0.0.0"
    ReadRegStr $1 HKCU "SOFTWARE\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_GUID}" "pv"
  ${EndIf}
  ${If} $1 != ""
  ${AndIf} $1 != "0.0.0.0"
    Return
  ${EndIf}
  IfSilent webviewDone
  MessageBox MB_YESNO|MB_ICONINFORMATION "Guardian needs Microsoft's free WebView2 Runtime (built into most Windows 10/11 PCs), which was not found here. Guardian will install anyway, but needs WebView2 to open.$\r$\n$\r$\nOpen Microsoft's WebView2 download page in your browser now?" IDYES openWebView IDNO webviewDone
  openWebView:
    ExecShell "open" "${WEBVIEW2_URL}"
  webviewDone:
FunctionEnd

Function KillRunningGuardian
  nsExec::Exec 'taskkill.exe /IM guardian.exe /F'
  Sleep 1000
FunctionEnd

Section "Guardian" SecGuardian
  Call KillRunningGuardian
  SetOutPath "$INSTDIR"
  File "/oname=guardian.exe" "${SOURCE_EXE}"
  File "${ROOT}\LICENSE"
  File "${ROOT}\ui\fonts\OFL-SchibstedGrotesk.txt"
  File "${ROOT}\ui\fonts\OFL-IBMPlexMono.txt"
  File "${ROOT}\README.md"
  File "${ROOT}\THIRD-PARTY-NOTICES.md"
  File "/oname=guardian.ico" "${ICON_FILE}"
  WriteUninstaller "$INSTDIR\uninstall.exe"

  CreateDirectory "$SMPROGRAMS\Guardian"
  CreateShortcut "$SMPROGRAMS\Guardian\Guardian.lnk" "$INSTDIR\guardian.exe" "" "$INSTDIR\guardian.ico" 0
  CreateShortcut "$SMPROGRAMS\Guardian\Uninstall Guardian.lnk" "$INSTDIR\uninstall.exe"
  CreateShortcut "$DESKTOP\Guardian.lnk" "$INSTDIR\guardian.exe" "" "$INSTDIR\guardian.ico" 0

  WriteRegStr HKCU "Software\Guardian" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Guardian" "DisplayName" "Guardian"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Guardian" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Guardian" "Publisher" "Guardian contributors"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Guardian" "DisplayIcon" "$INSTDIR\guardian.ico"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Guardian" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Guardian" "UninstallString" "$INSTDIR\uninstall.exe"
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Guardian" "NoModify" 1
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Guardian" "NoRepair" 1
SectionEnd

Section "Uninstall"
  Call un.KillRunningGuardian
  Delete "$INSTDIR\guardian.exe"
  Delete "$INSTDIR\guardian.ico"
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\README.md"
  Delete "$INSTDIR\THIRD-PARTY-NOTICES.md"
  Delete "$INSTDIR\OFL-SchibstedGrotesk.txt"
  Delete "$INSTDIR\OFL-IBMPlexMono.txt"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"

  Delete "$SMPROGRAMS\Guardian\Guardian.lnk"
  Delete "$SMPROGRAMS\Guardian\Uninstall Guardian.lnk"
  RMDir "$SMPROGRAMS\Guardian"
  Delete "$DESKTOP\Guardian.lnk"

  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "Guardian"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Guardian"
  DeleteRegKey HKCU "Software\Guardian"
SectionEnd

Function un.KillRunningGuardian
  nsExec::Exec 'taskkill.exe /IM guardian.exe /F'
  Sleep 1000
FunctionEnd

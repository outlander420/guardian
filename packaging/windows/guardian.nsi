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

Name "Guardian"
Caption "Guardian ${VERSION}"
OutFile "${OUT_FILE}"
InstallDir "$LOCALAPPDATA\Programs\Guardian"
InstallDirRegKey HKCU "Software\Guardian" "InstallDir"
RequestExecutionLevel user
SetCompressor /SOLID zlib

!include "MUI2.nsh"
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

Section "Guardian" SecGuardian
  SetOutPath "$INSTDIR"
  File "${SOURCE_EXE}"
  File "${ROOT}\LICENSE"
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
  Delete "$INSTDIR\guardian.exe"
  Delete "$INSTDIR\guardian.ico"
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\README.md"
  Delete "$INSTDIR\THIRD-PARTY-NOTICES.md"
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

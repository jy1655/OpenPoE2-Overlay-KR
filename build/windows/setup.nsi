Unicode true
RequestExecutionLevel user
!include "MUI2.nsh"
Name "OpenPoE2 Overlay KR"
OutFile "OpenPoE2-Overlay-KR-Setup.exe"
InstallDir "$LOCALAPPDATA\Programs\OpenPoE2-Overlay-KR"
!define MUI_ICON "${__FILEDIR__}\icon.ico"
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "Korean"
!define UNKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\OpenPoE2-Overlay-KR"

Section "OpenPoE2 Overlay KR 설치 (필수)"
  SectionIn RO
  SetOutPath "$INSTDIR"
  File /oname=OpenPoE2-Overlay-KR.exe "openpoe2-overlay-kr-windows-amd64.exe"
  CreateShortcut "$SMPROGRAMS\OpenPoE2 Overlay KR.lnk" "$INSTDIR\OpenPoE2-Overlay-KR.exe" "-show"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  WriteRegStr HKCU "${UNKEY}" "DisplayName" "OpenPoE2 Overlay KR"
  WriteRegStr HKCU "${UNKEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
SectionEnd
Section /o "바탕 화면에 바로 가기 만들기"
  CreateShortcut "$DESKTOP\OpenPoE2 Overlay KR.lnk" "$INSTDIR\OpenPoE2-Overlay-KR.exe" "-show"
SectionEnd
Section /o "Windows 시작 시 실행"
  ExecWait '"$INSTDIR\OpenPoE2-Overlay-KR.exe" -enable-startup' $0
  StrCmp $0 0 +2
  MessageBox MB_OK "자동 시작을 설정하지 못했습니다. Windows 시작 앱 설정을 확인하세요."
SectionEnd

Section "Uninstall"
  IfFileExists "$INSTDIR\OpenPoE2-Overlay-KR.exe" 0 removed
  ClearErrors
  Delete "$INSTDIR\OpenPoE2-Overlay-KR.exe"
  IfErrors 0 +3
  MessageBox MB_OK "OpenPoE2 Overlay KR을 종료한 뒤 다시 시도하세요."
  Abort
  removed:
  ReadRegStr $0 HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "OpenPoE2OverlayKR"
  StrCmp $0 '"$INSTDIR\OpenPoE2-Overlay-KR.exe"' 0 +2
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "OpenPoE2OverlayKR"
  Delete "$SMPROGRAMS\OpenPoE2 Overlay KR.lnk"
  Delete "$DESKTOP\OpenPoE2 Overlay KR.lnk"
  DeleteRegKey HKCU "${UNKEY}"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  MessageBox MB_YESNO|MB_DEFBUTTON2 "설정과 저장한 데이터를 모두 삭제할까요?$\r$\n$APPDATA\OpenPoE2-Overlay-KR" /SD IDNO IDNO keep
  RMDir /r "$APPDATA\OpenPoE2-Overlay-KR"
  keep:
SectionEnd

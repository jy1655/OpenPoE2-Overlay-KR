Unicode true
RequestExecutionLevel user
!include "MUI2.nsh"
!include "LogicLib.nsh"
Name "OpenPoE2 Overlay KR"
OutFile "OpenPoE2-Overlay-KR-Setup.exe"
InstallDir "$LOCALAPPDATA\Programs\OpenPoE2-Overlay-KR"
!define MUI_ICON "${__FILEDIR__}\icon.ico"
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\OpenPoE2-Overlay-KR.exe"
!define MUI_FINISHPAGE_RUN_PARAMETERS "-show"
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "Korean"
VIProductVersion "${APP_VERSION}.0"
VIAddVersionKey "ProductVersion" "${APP_VERSION}"
VIAddVersionKey "FileVersion" "${APP_VERSION}"
VIAddVersionKey "ProductName" "OpenPoE2 Overlay KR"
VIAddVersionKey "FileDescription" "OpenPoE2 Overlay KR 설치 프로그램"
VIAddVersionKey "LegalCopyright" "OpenPoE2 Overlay KR contributors"
!define UNKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\OpenPoE2-Overlay-KR"
!define WVKEY "Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

Function HasWebView2
  SetRegView 32
  ReadRegStr $R0 HKLM "${WVKEY}" "pv"
  ${If} $R0 == ""
  ${OrIf} $R0 == "0.0.0.0"
    ReadRegStr $R0 HKCU "${WVKEY}" "pv"
  ${EndIf}
  ${If} $R0 == "0.0.0.0"
    StrCpy $R0 ""
  ${EndIf}
FunctionEnd

Function EnsureWebView2
  Call HasWebView2
  StrCmp $R0 "" 0 done
  InitPluginsDir
  SetOutPath "$PLUGINSDIR"
  File /oname=MicrosoftEdgeWebview2Setup.exe "${WEBVIEW2_BOOTSTRAPPER}"
  retry:
  DetailPrint "Microsoft WebView2를 설치하는 중입니다."
  ExecWait '"$PLUGINSDIR\MicrosoftEdgeWebview2Setup.exe" /silent /install' $0
  Call HasWebView2
  StrCmp $R0 "" 0 done
  MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "WebView2를 설치하지 못했습니다. 인터넷 연결을 확인하고 다시 시도하세요." /SD IDCANCEL IDRETRY retry
  SetErrorLevel 1
  Abort
  done:
FunctionEnd

Section "OpenPoE2 Overlay KR 설치 (필수)"
  SectionIn RO
  Call EnsureWebView2
  SetOutPath "$INSTDIR"
  File /oname=OpenPoE2-Overlay-KR.exe "openpoe2-overlay-kr-windows-amd64.exe"
  File "frontend/dist/release-docs/START-HERE-ko.txt"
  File "frontend/dist/release-docs/LICENSE.txt"
  File "frontend/dist/release-docs/NOTICE.txt"
  File "frontend/dist/release-docs/THIRD-PARTY.txt"
  CreateShortcut "$SMPROGRAMS\OpenPoE2 Overlay KR.lnk" "$INSTDIR\OpenPoE2-Overlay-KR.exe" "-show"
  CreateShortcut "$SMPROGRAMS\OpenPoE2 Overlay KR 시작 안내.lnk" "$INSTDIR\START-HERE-ko.txt"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  WriteRegStr HKCU "${UNKEY}" "DisplayName" "OpenPoE2 Overlay KR"
  WriteRegStr HKCU "${UNKEY}" "DisplayVersion" "${APP_VERSION}"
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
  Delete "$SMPROGRAMS\OpenPoE2 Overlay KR 시작 안내.lnk"
  Delete "$INSTDIR\START-HERE-ko.txt"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\NOTICE.txt"
  Delete "$INSTDIR\THIRD-PARTY.txt"
  Delete "$DESKTOP\OpenPoE2 Overlay KR.lnk"
  DeleteRegKey HKCU "${UNKEY}"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  MessageBox MB_YESNO|MB_DEFBUTTON2 "설정과 저장한 데이터를 모두 삭제할까요?$\r$\n$APPDATA\OpenPoE2-Overlay-KR" /SD IDNO IDNO keep
  RMDir /r "$APPDATA\OpenPoE2-Overlay-KR"
  keep:
SectionEnd

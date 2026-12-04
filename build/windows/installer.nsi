!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "x64.nsh"

Unicode true
Name "XMind Lite"
OutFile "..\..\dist\XMind-Lite-Desktop-Setup.exe"
InstallDir "$LOCALAPPDATA\Programs\XMind Lite"
InstallDirRegKey HKCU "Software\XMindLite" "InstallDir"
RequestExecutionLevel user
SetCompressor /SOLID lzma
!define MUI_ICON "app.ico"
!define MUI_UNICON "app.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\XMind Lite.exe"
!define MUI_FINISHPAGE_RUN_TEXT "打开 XMind Lite"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"

Function .onInit
  ${IfNot} ${RunningX64}
    MessageBox MB_ICONSTOP "XMind Lite 需要 Windows x64。"
    Abort
  ${EndIf}
FunctionEnd

Section "XMind Lite" Main
  SetShellVarContext current
  SetOutPath "$INSTDIR"
  File "..\..\dist\XMind Lite.exe"
  File "..\..\dist\xmind-lite.exe"
  File "..\..\LICENSE"
  File "..\..\dist\desktop-third-party-licenses.txt"
  !if /FileExists "..\..\dist\MicrosoftEdgeWebView2RuntimeInstallerX64.exe"
    File "..\..\dist\MicrosoftEdgeWebView2RuntimeInstallerX64.exe"
  !endif
  WriteUninstaller "$INSTDIR\卸载 XMind Lite.exe"
  CreateDirectory "$SMPROGRAMS\XMind Lite"
  CreateShortcut "$SMPROGRAMS\XMind Lite\XMind Lite.lnk" "$INSTDIR\XMind Lite.exe"
  CreateShortcut "$DESKTOP\XMind Lite.lnk" "$INSTDIR\XMind Lite.exe"
  WriteRegStr HKCU "Software\XMindLite" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "Software\Classes\XMindLite.Document" "" "XMind 导图"
  WriteRegStr HKCU "Software\Classes\XMindLite.Document\DefaultIcon" "" '"$INSTDIR\XMind Lite.exe",0'
  WriteRegStr HKCU "Software\Classes\XMindLite.Document\shell\open\command" "" '"$INSTDIR\XMind Lite.exe" "%1"'
  WriteRegStr HKCU "Software\Classes\.xmind\OpenWithProgids" "XMindLite.Document" ""
  WriteRegStr HKCU "Software\Classes\Applications\XMind Lite.exe\shell\open\command" "" '"$INSTDIR\XMind Lite.exe" "%1"'
  WriteRegStr HKCU "Software\Classes\Applications\XMind Lite.exe\SupportedTypes" ".xmind" ""
  WriteRegStr HKCU "Software\XMindLite\Capabilities" "ApplicationName" "XMind Lite"
  WriteRegStr HKCU "Software\XMindLite\Capabilities" "ApplicationDescription" "本机思维导图编辑器"
  WriteRegStr HKCU "Software\XMindLite\Capabilities\FileAssociations" ".xmind" "XMindLite.Document"
  WriteRegStr HKCU "Software\RegisteredApplications" "XMind Lite" "Software\XMindLite\Capabilities"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\XMindLite" "DisplayName" "XMind Lite"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\XMindLite" "DisplayVersion" "0.2.0"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\XMindLite" "DisplayIcon" "$INSTDIR\XMind Lite.exe"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\XMindLite" "UninstallString" '"$INSTDIR\卸载 XMind Lite.exe"'
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\XMindLite" "NoModify" 1
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\XMindLite" "NoRepair" 1
  System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'
SectionEnd

Section "Uninstall"
  SetShellVarContext current
  Delete "$DESKTOP\XMind Lite.lnk"
  Delete "$SMPROGRAMS\XMind Lite\XMind Lite.lnk"
  RMDir "$SMPROGRAMS\XMind Lite"
  DeleteRegValue HKCU "Software\Classes\.xmind\OpenWithProgids" "XMindLite.Document"
  DeleteRegKey HKCU "Software\Classes\XMindLite.Document"
  DeleteRegKey HKCU "Software\Classes\Applications\XMind Lite.exe"
  DeleteRegValue HKCU "Software\RegisteredApplications" "XMind Lite"
  DeleteRegKey HKCU "Software\XMindLite\Capabilities"
  DeleteRegValue HKCU "Software\XMindLite" "InstallDir"
  DeleteRegKey /ifempty HKCU "Software\XMindLite"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\XMindLite"
  Delete "$INSTDIR\XMind Lite.exe"
  Delete "$INSTDIR\xmind-lite.exe"
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\desktop-third-party-licenses.txt"
  Delete "$INSTDIR\MicrosoftEdgeWebView2RuntimeInstallerX64.exe"
  Delete "$INSTDIR\卸载 XMind Lite.exe"
  RMDir "$INSTDIR"
  System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'
SectionEnd

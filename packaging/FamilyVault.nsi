Unicode true
RequestExecutionLevel user
ManifestSupportedOS all
CRCCheck force
AllowSkipFiles off
SetCompressor zlib
Name "Family Vault"
OutFile "${OUTPUT}"
InstallDir "$LOCALAPPDATA\Programs\Family Vault"
ShowInstDetails nevershow
ShowUninstDetails nevershow
VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "Family Vault"
VIAddVersionKey "CompanyName" "mayankdev-oss"
VIAddVersionKey "FileDescription" "Family Vault offline setup for Windows x64"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "mayankdev-oss"

!include "MUI2.nsh"
!include "x64.nsh"
!include "WinVer.nsh"
!include "${FILE_LIST}"
!define REGKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\GreatSage.FamilyVault"
!define MUI_ICON "FamilyVault.ico"
!define MUI_UNICON "FamilyVault.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP "sidebar.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "sidebar.bmp"
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE "Install Family Vault"
!define MUI_WELCOMEPAGE_TEXT "Set up Family Vault ${VERSION} for this Windows account. Setup includes offline face search and installs Microsoft Edge WebView2 Runtime if needed.$\r$\n$\r$\nFace indexing stays off in new vaults until you enable it.$\r$\n$\r$\nThis is a prototype. Use disposable copies and keep independent originals."
!define MUI_WELCOMEPAGE_BUTTON "Install"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_TITLE "Family Vault is ready"
!define MUI_FINISHPAGE_TEXT "Setup verified the application, storage libraries and face models. Keep your vault outside the application folder."
!define MUI_FINISHPAGE_RUN "$INSTDIR\FamilyVault.exe"
!define MUI_FINISHPAGE_RUN_NOTCHECKED
!insertmacro MUI_PAGE_FINISH
!define MUI_UNCONFIRMPAGE_TEXT_TOP "Remove Family Vault from this account? Your vaults, original photos, backups and the shared WebView2 runtime will be kept."
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_UNPAGE_FINISH
!insertmacro MUI_LANGUAGE "English"

Function .onInit
  SetShellVarContext current
  SetRegView 64
  ${IfNot} ${IsNativeAMD64}
  ${OrIfNot} ${AtLeastWin11}
    MessageBox MB_OK|MB_ICONSTOP "Family Vault requires Windows 11 on an x64 PC." /SD IDOK
    SetErrorLevel 2
    Abort
  ${EndIf}
FunctionEnd

Section "Family Vault"
  ; Refuse an existing directory rather than overwriting unrelated files.
  IfFileExists "$INSTDIR\*.*" 0 fresh
    MessageBox MB_OK|MB_ICONSTOP "The Family Vault folder already exists. Uninstall the previous version first. Keep any vaults and personal files outside the application folder." /SD IDOK
    SetErrorLevel 3
    Abort
fresh:
  ${If} $INSTDIR == "$LOCALAPPDATA\Programs\Family Vault"
    IfFileExists "$SMPROGRAMS\Family Vault.lnk" conflict
    ClearErrors
    ReadRegStr $0 HKCU "${REGKEY}" "InstallLocation"
    IfErrors available
conflict:
    MessageBox MB_OK|MB_ICONSTOP "An existing Family Vault registration or shortcut was found. Remove the previous installation before continuing." /SD IDOK
    SetErrorLevel 3
    Abort
available:
  ${EndIf}
  ClearErrors
  SetDetailsPrint none
  SetOutPath "$INSTDIR"
  !insertmacro InstallPayload
  SetDetailsPrint both
  DetailPrint "Checking Microsoft Edge WebView2 Runtime"
  ClearErrors
  ExecWait '"$INSTDIR\FamilyVault.exe" --check-webview' $0
  IfErrors failed
  ${If} $0 == 12
    DetailPrint "Installing the bundled WebView2 Runtime"
    InitPluginsDir
    SetDetailsPrint none
    SetCompress off
    File "/oname=$PLUGINSDIR\WebView2.exe" "${WEBVIEW}"
    SetCompress auto
    SetDetailsPrint both
    ClearErrors
    ExecWait '"$PLUGINSDIR\WebView2.exe" /silent /install' $0
    IfErrors failed
    ${If} $0 != 0
      Goto failed
    ${EndIf}
  ${ElseIf} $0 != 0
    Goto failed
  ${EndIf}

  DetailPrint "Verifying release files and loading the offline models"
  ClearErrors
  ExecWait '"$INSTDIR\FamilyVault.exe" --verify-package ${PIN}' $0
  IfErrors failed
  ${If} $0 != 0
    Goto failed
  ${EndIf}
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  IfErrors failed
  ; An explicit /D= override creates an isolated copy without registration.
  ${If} $INSTDIR == "$LOCALAPPDATA\Programs\Family Vault"
    CreateShortcut "$SMPROGRAMS\Family Vault.lnk" "$INSTDIR\FamilyVault.exe"
    WriteRegStr HKCU "${REGKEY}" "DisplayName" "Family Vault"
    WriteRegStr HKCU "${REGKEY}" "Publisher" "mayankdev-oss"
    WriteRegStr HKCU "${REGKEY}" "DisplayVersion" "${VERSION}"
    WriteRegStr HKCU "${REGKEY}" "DisplayIcon" "$INSTDIR\FamilyVault.exe"
    WriteRegStr HKCU "${REGKEY}" "InstallLocation" "$INSTDIR"
    WriteRegStr HKCU "${REGKEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
    WriteRegStr HKCU "${REGKEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
    WriteRegDWORD HKCU "${REGKEY}" "NoModify" 1
    WriteRegDWORD HKCU "${REGKEY}" "NoRepair" 1
    WriteRegDWORD HKCU "${REGKEY}" "EstimatedSize" ${SIZE_KB}
    IfErrors registrationFailed
  ${EndIf}
  Goto done
registrationFailed:
  Delete "$SMPROGRAMS\Family Vault.lnk"
  DeleteRegKey HKCU "${REGKEY}"
failed:
  SetOutPath "$TEMP"
  SetDetailsPrint none
  !insertmacro RemovePayload
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  MessageBox MB_OK|MB_ICONSTOP "Setup could not install or verify Family Vault. Check available space and the WebView2 installation, then retry." /SD IDOK
  SetErrorLevel 4
  Abort
done:
SectionEnd

Section "Uninstall"
  SetShellVarContext current
  SetRegView 64
  SetDetailsPrint none
  SetOutPath "$TEMP"
  ClearErrors
  Delete "$INSTDIR\FamilyVault.exe"
  IfErrors inUse
  !insertmacro RemovePayload
  ReadRegStr $0 HKCU "${REGKEY}" "InstallLocation"
  ${If} $0 == $INSTDIR
    Delete "$SMPROGRAMS\Family Vault.lnk"
    DeleteRegKey HKCU "${REGKEY}"
  ${EndIf}
  Delete "$INSTDIR\Uninstall.exe"
  ; Intentionally nonrecursive. Unrecognized files always survive.
  RMDir "$INSTDIR"
  Goto done
inUse:
  MessageBox MB_OK|MB_ICONSTOP "Close Family Vault before uninstalling." /SD IDOK
  SetErrorLevel 5
  Abort
done:
SectionEnd

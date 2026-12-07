; Gungnir VPN Windows v1.0 Installer (Inno Setup 6)
; Per TDD v3.5 ADR-007:
; - Installs into %ProgramFiles%\Gungnir VPN with single UAC prompt at install time
; - Registers GungnirVPNDaemon service with SDDL allowing standard users (IU/BU) start/stop
; - Bundles bin\wintun.dll directly alongside bin\xray.exe
; - Explicitly EXCLUDES winws.exe and WinDivert drivers (downloaded separately by daemon)

#ifndef MyAppName
  #define MyAppName "Gungnir VPN"
#endif
#ifndef MyAppVersion
  #define MyAppVersion "1.1.1"
#endif
#ifndef MyAppPublisher
  #define MyAppPublisher "Gungnir VPN"
#endif
#ifndef MyAppExeName
  #define MyAppExeName "gungnir_vpn.exe"
#endif
#ifndef MyDaemonExeName
  #define MyDaemonExeName "gungnir-daemon.exe"
#endif
#ifndef MyServiceName
  #define MyServiceName "GungnirVPNDaemon"
#endif
#ifndef MyServiceDisplayName
  #define MyServiceDisplayName "Gungnir VPN Daemon"
#endif
#ifndef MyServiceSDDL
  ; SY/BA = Full Control (GA); IU (S-1-5-4) & BU = Start (RP) + Stop (WP) + Query/Read (CCLCSWLOCRRC)
  #define MyServiceSDDL "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;RPWPCCLCSWLOCRRC;;;IU)(A;;RPWPCCLCSWLOCRRC;;;BU)"
#endif
#ifndef AppBuildDir
  #define AppBuildDir "..\..\app\build\windows\x64\runner\Release"
#endif
#ifndef StagingDir
  #define StagingDir "dist\staging"
#endif

[Setup]
; Non-GUID AppId avoids hardcoded UUIDs while uniquely identifying the Windows installer.
AppId=GungnirVPN
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppPublisher={#MyAppPublisher}
; {autopf} resolves to %ProgramFiles% under x64compatible + PrivilegesRequired=admin.
DefaultDirName={autopf}\Gungnir VPN
DisableProgramGroupPage=yes
PrivilegesRequired=admin
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
Compression=lzma2/ultra64
SolidCompression=yes
WizardStyle=modern
SetupIconFile=..\..\app\windows\runner\resources\app_icon.ico
UninstallDisplayIcon={app}\{#MyAppExeName}
OutputDir=dist
OutputBaseFilename=GungnirVPN-Setup-{#MyAppVersion}
CloseApplications=yes
RestartApplications=no
ChangesAssociations=yes

[Languages]
Name: "russian"; MessagesFile: "compiler:Languages\Russian.isl"
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Dirs]
Name: "{commonappdata}\Gungnir VPN"; Permissions: admins-full system-full

[Files]
; Flutter Windows desktop UI runtime (explicitly excludes DPI bypass binaries)
Source: "{#AppBuildDir}\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs; Excludes: "*.pdb,winws.exe,WinDivert*,windivert*"
; Privileged Go Windows Service daemon
Source: "{#StagingDir}\{#MyDaemonExeName}"; DestDir: "{app}"; Flags: ignoreversion
; Xray core binary and Wintun driver co-located in {app}\bin
Source: "{#StagingDir}\bin\xray.exe"; DestDir: "{app}\bin"; Flags: ignoreversion
Source: "{#StagingDir}\bin\wintun.dll"; DestDir: "{app}\bin"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"; IconFilename: "{app}\{#MyAppExeName}"; IconIndex: 0
Name: "{autodesktop}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"; IconFilename: "{app}\{#MyAppExeName}"; IconIndex: 0; Tasks: desktopicon

[InstallDelete]
; Remove legacy per-user shortcuts that may shadow the all-users Start Menu/Desktop icon with stale cache.
Type: files; Name: "{userprograms}\{#MyAppName}.lnk"
Type: files; Name: "{userdesktop}\{#MyAppName}.lnk"

[Run]
; Register or update the Windows service pointing to %ProgramFiles%\Gungnir VPN\gungnir-daemon.exe
Filename: "{sys}\cmd.exe"; Parameters: "/c ""{sys}\sc.exe query {#MyServiceName} >nul 2>&1 || {sys}\sc.exe create {#MyServiceName} binPath= ""\""{app}\{#MyDaemonExeName}\"""" start= auto DisplayName= ""{#MyServiceDisplayName}"""""; Flags: runhidden waituntilterminated; StatusMsg: "Registering {#MyServiceDisplayName}..."
Filename: "{sys}\sc.exe"; Parameters: "config {#MyServiceName} binPath= ""\""{app}\{#MyDaemonExeName}\"""" start= auto DisplayName= ""{#MyServiceDisplayName}"""; Flags: runhidden waituntilterminated
Filename: "{sys}\sc.exe"; Parameters: "failure {#MyServiceName} reset= 86400 actions= restart/5000/restart/10000/restart/30000"; Flags: runhidden waituntilterminated
; Apply SDDL granting standard users (IU/BU) start/stop permissions without repeated UAC prompts
Filename: "{sys}\sc.exe"; Parameters: "sdset {#MyServiceName} ""{#MyServiceSDDL}"""; Flags: runhidden waituntilterminated; StatusMsg: "Configuring service permissions..."
; Verify xray.exe, wintun.dll co-location, and loopback ports
Filename: "{app}\{#MyDaemonExeName}"; Parameters: "--self-test --xray-bin ""{app}\bin\xray.exe"""; Flags: runhidden waituntilterminated; StatusMsg: "Verifying daemon environment..."
; Start service immediately
Filename: "{sys}\sc.exe"; Parameters: "start {#MyServiceName}"; Flags: runhidden waituntilterminated; StatusMsg: "Starting {#MyServiceDisplayName}..."
; Optional launch of the unprivileged UI as the original interactive user (ADR-005)
Filename: "{app}\{#MyAppExeName}"; Description: "{cm:LaunchProgram,{#StringChange(MyAppName, '&', '&&')}}"; Flags: nowait postinstall skipifsilent runasoriginaluser

[UninstallRun]
Filename: "{sys}\sc.exe"; Parameters: "stop {#MyServiceName}"; Flags: runhidden waituntilterminated; RunOnceId: "StopGungnirDaemon"
Filename: "{sys}\sc.exe"; Parameters: "delete {#MyServiceName}"; Flags: runhidden waituntilterminated; RunOnceId: "DeleteGungnirDaemon"

[Code]
procedure StopExistingService();
var
  SysDir: String;
  ResultCode: Integer;
  Attempts: Integer;
begin
  SysDir := ExpandConstant('{sys}');
  if Exec(SysDir + '\sc.exe', 'stop {#MyServiceName}', '', SW_HIDE, ewWaitUntilTerminated, ResultCode) then
  begin
    { Skip waiting when the service is absent (1060) or already stopped (1062). }
    if (ResultCode = 1060) or (ResultCode = 1062) then
      Exit;
    { Wait up to 5 seconds for SCM to stop GungnirVPNDaemon and release binary handles before [Files]. }
    for Attempts := 1 to 20 do
    begin
      if Exec(SysDir + '\cmd.exe',
        '/c ""' + SysDir + '\sc.exe" query {#MyServiceName} | "' + SysDir + '\findstr.exe" /I /C:"STOPPED" >nul"',
        '', SW_HIDE, ewWaitUntilTerminated, ResultCode) and (ResultCode = 0) then
        Exit;
      Sleep(250);
    end;
  end;
end;

const
  SHCNE_UPDATEITEM = $00002000;
  SHCNE_ASSOCCHANGED = $08000000;
  SHCNF_IDLIST = $0000;
  SHCNF_PATHW = $0005;

procedure SHChangeNotifyItem(wEventId: LongInt; uFlags: Cardinal; dwItem1: String; dwItem2: Integer);
  external 'SHChangeNotify@shell32.dll stdcall';
procedure SHChangeNotifyAssoc(wEventId: LongInt; uFlags: Cardinal; dwItem1, dwItem2: Integer);
  external 'SHChangeNotify@shell32.dll stdcall';

procedure RefreshShellIconCache();
var
  SysDir: String;
  ResultCode: Integer;
begin
  SHChangeNotifyItem(SHCNE_UPDATEITEM, SHCNF_PATHW, ExpandConstant('{app}\{#MyAppExeName}'), 0);
  SHChangeNotifyItem(SHCNE_UPDATEITEM, SHCNF_PATHW, ExpandConstant('{autoprograms}\{#MyAppName}.lnk'), 0);
  SHChangeNotifyItem(SHCNE_UPDATEITEM, SHCNF_PATHW, ExpandConstant('{autodesktop}\{#MyAppName}.lnk'), 0);
  SHChangeNotifyAssoc(SHCNE_ASSOCCHANGED, SHCNF_IDLIST, 0, 0);
  SysDir := ExpandConstant('{sys}');
  Exec(SysDir + '\ie4uinit.exe', '-show', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  Result := '';
  StopExistingService();
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep = ssPostInstall then
  begin
    RefreshShellIconCache();
  end;
end;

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
  #define MyAppVersion "0.2.1"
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
; Register the Windows service if missing; binPath update is verified in ConfigureDaemonService before start
Filename: "{sys}\cmd.exe"; Parameters: "/c ""{sys}\sc.exe query {#MyServiceName} >nul 2>&1 || {sys}\sc.exe create {#MyServiceName} binPath= ""\""{app}\{#MyDaemonExeName}\"""" start= auto DisplayName= ""{#MyServiceDisplayName}"""""; Flags: runhidden waituntilterminated; StatusMsg: "Registering {#MyServiceDisplayName}..."
Filename: "{sys}\sc.exe"; Parameters: "failure {#MyServiceName} reset= 86400 actions= restart/5000/restart/10000/restart/30000"; Flags: runhidden waituntilterminated; Check: ConfigureDaemonService
; Apply SDDL granting standard users (IU/BU) start/stop permissions without repeated UAC prompts
Filename: "{sys}\sc.exe"; Parameters: "sdset {#MyServiceName} ""{#MyServiceSDDL}"""; Flags: runhidden waituntilterminated; StatusMsg: "Configuring service permissions..."; Check: ShouldContinueServiceSetup
; Verify xray.exe, wintun.dll co-location, and loopback ports before starting the service
Filename: "{sys}\sc.exe"; Parameters: "start {#MyServiceName}"; Flags: runhidden waituntilterminated; StatusMsg: "Starting {#MyServiceDisplayName}..."; Check: ShouldStartDaemonService
; Optional launch of the unprivileged UI as the original interactive user (ADR-005)
Filename: "{app}\{#MyAppExeName}"; Description: "{cm:LaunchProgram,{#StringChange(MyAppName, '&', '&&')}}"; Flags: nowait postinstall skipifsilent runasoriginaluser; Check: ShouldLaunchUiAfterInstall

[UninstallRun]
Filename: "{sys}\sc.exe"; Parameters: "stop {#MyServiceName}"; Flags: runhidden waituntilterminated; RunOnceId: "StopGungnirDaemon"
Filename: "{sys}\sc.exe"; Parameters: "delete {#MyServiceName}"; Flags: runhidden waituntilterminated; RunOnceId: "DeleteGungnirDaemon"

[Code]
const
  PROCESS_TERMINATE = $0001;
  PROCESS_QUERY_LIMITED_INFORMATION = $1000;
  SYNCHRONIZE = $00100000;

  SC_MANAGER_CONNECT = $0001;
  SERVICE_QUERY_STATUS = $0004;
  SC_STATUS_PROCESS_INFO = 0;
  SERVICE_RUNNING = 4;

  WAIT_OBJECT_0 = $00000000;
  WAIT_ABANDONED = $00000080;
  WAIT_TIMEOUT = $00000102;
  ERROR_FILE_NOT_FOUND = 2;
  ERROR_ACCESS_DENIED = 5;
  ERROR_ALREADY_EXISTS = 183;

  SMTO_ABORTIFHUNG = $0002;
  WM_CLOSE = $0010;

  GENERIC_READ = $80000000;
  GENERIC_WRITE = $40000000;
  OPEN_EXISTING = 3;
  INVALID_HANDLE_VALUE = $FFFFFFFF;

  UI_SINGLE_INSTANCE_MUTEX_NAME = 'Local\GungnirVPN.UI.SingleInstance.Mutex';
  RUNNER_CONTROL_WINDOW_CLASS = 'GungnirVPN.Runner.ControlWindow';
  RUNNER_CONTROL_WINDOW_TITLE = 'GungnirVPN.Runner.ControlWindow';
  RUNNER_LEGACY_WINDOW_CLASS = 'FLUTTER_RUNNER_WIN32_WINDOW';
  RUNNER_LEGACY_WINDOW_TITLE = 'Gungnir VPN';
  RUNNER_EXIT_MESSAGE_NAME = 'GungnirVPN.Runner.Exit.v1';
  RUNNER_CMD_EXIT = 2;
  UNINSTALL_REG_KEY = 'SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\GungnirVPN_is1';

  SHCNE_UPDATEITEM = $00002000;
  SHCNE_ASSOCCHANGED = $08000000;
  SHCNF_IDLIST = $0000;
  SHCNF_PATHW = $0005;

type
  THandleArray = array of THandle;
  TStringArray = array of String;

var
  DaemonVerificationFailed: Boolean;
  DaemonFailureMessage: String;
  UiStopFailed: Boolean;
  PostInstallReached: Boolean;
  UiInstallMutex: THandle;
  UiInstallMutexOwned: Boolean;
  SavedPreviousInstallDir: String;
  PreviousInstallDirCaptured: Boolean;

function RegisterWindowMessageW(lpString: String): Cardinal;
  external 'RegisterWindowMessageW@user32.dll stdcall';
function FindWindowExW(hwndParent, hwndChildAfter: HWND; lpszClass, lpszWindow: String): HWND;
  external 'FindWindowExW@user32.dll stdcall';
function GetWindowThreadProcessId(hWnd: HWND; var lpdwProcessId: Cardinal): Cardinal;
  external 'GetWindowThreadProcessId@user32.dll stdcall';
function SendMessageTimeoutW(
  hWnd: HWND;
  Msg: Cardinal;
  wParam: LongInt;
  lParam: LongInt;
  fuFlags: Cardinal;
  uTimeout: Cardinal;
  var lpdwResult: Cardinal
): LongInt;
  external 'SendMessageTimeoutW@user32.dll stdcall';
function OpenProcess(dwDesiredAccess: Cardinal; bInheritHandle: Integer; dwProcessId: Cardinal): THandle;
  external 'OpenProcess@kernel32.dll stdcall';
function QueryFullProcessImageNameW(
  hProcess: THandle;
  dwFlags: Cardinal;
  lpExeName: String;
  var lpdwSize: Cardinal
): Integer;
  external 'QueryFullProcessImageNameW@kernel32.dll stdcall';
function CreateMutexW(lpMutexAttributes: Cardinal; bInitialOwner: Integer; lpName: String): THandle;
  external 'CreateMutexW@kernel32.dll stdcall';
function OpenMutexW(dwDesiredAccess: Cardinal; bInheritHandle: Integer; lpName: String): THandle;
  external 'OpenMutexW@kernel32.dll stdcall';
function ReleaseMutex(hMutex: THandle): Integer;
  external 'ReleaseMutex@kernel32.dll stdcall';
function WaitForSingleObject(hHandle: THandle; dwMilliseconds: Cardinal): Cardinal;
  external 'WaitForSingleObject@kernel32.dll stdcall';
function TerminateProcess(hProcess: THandle; uExitCode: Cardinal): Integer;
  external 'TerminateProcess@kernel32.dll stdcall';
function CloseHandle(hObject: THandle): Integer;
  external 'CloseHandle@kernel32.dll stdcall';
function OpenSCManagerW(lpMachineName, lpDatabaseName: Cardinal; dwDesiredAccess: Cardinal): THandle;
  external 'OpenSCManagerW@advapi32.dll stdcall';
function OpenServiceW(hSCManager: THandle; lpServiceName: String; dwDesiredAccess: Cardinal): THandle;
  external 'OpenServiceW@advapi32.dll stdcall';
function QueryServiceStatusEx(
  hService: THandle;
  InfoLevel: Cardinal;
  lpBuffer: String;
  cbBufSize: Cardinal;
  var pcbBytesNeeded: Cardinal
): Integer;
  external 'QueryServiceStatusEx@advapi32.dll stdcall';
function CloseServiceHandle(hSCObject: THandle): Integer;
  external 'CloseServiceHandle@advapi32.dll stdcall';
function CreateFileW(
  lpFileName: String;
  dwDesiredAccess: Cardinal;
  dwShareMode: Cardinal;
  lpSecurityAttributes: Cardinal;
  dwCreationDisposition: Cardinal;
  dwFlagsAndAttributes: Cardinal;
  hTemplateFile: THandle
): THandle;
  external 'CreateFileW@kernel32.dll stdcall';

procedure SHChangeNotifyItem(wEventId: LongInt; uFlags: Cardinal; dwItem1: String; dwItem2: Integer);
  external 'SHChangeNotify@shell32.dll stdcall';
procedure SHChangeNotifyAssoc(wEventId: LongInt; uFlags: Cardinal; dwItem1, dwItem2: Integer);
  external 'SHChangeNotify@shell32.dll stdcall';

function IsFileUnlocked(const FilePath: String): Boolean;
var
  Handle: THandle;
begin
  if not FileExists(FilePath) then
  begin
    Result := True;
    Exit;
  end;
  Handle := CreateFileW(
    FilePath,
    GENERIC_READ or GENERIC_WRITE,
    0,
    0,
    OPEN_EXISTING,
    FILE_ATTRIBUTE_NORMAL,
    0
  );
  if (Handle <> 0) and (Handle <> INVALID_HANDLE_VALUE) then
  begin
    CloseHandle(Handle);
    Result := True;
  end
  else
  begin
    Result := False;
  end;
end;

function WaitForFileUnlock(const FilePath: String; TimeoutMs: Integer): Boolean;
var
  Elapsed: Integer;
begin
  Elapsed := 0;
  while Elapsed <= TimeoutMs do
  begin
    if IsFileUnlocked(FilePath) then
    begin
      Result := True;
      Exit;
    end;
    Sleep(100);
    Elapsed := Elapsed + 100;
  end;
  Result := IsFileUnlocked(FilePath);
end;

function GetProcessImagePath(ProcessHandle: THandle; var ExePath: String): Boolean;
var
  BufLen: Cardinal;
begin
  BufLen := 1024;
  SetLength(ExePath, BufLen);
  if QueryFullProcessImageNameW(ProcessHandle, 0, ExePath, BufLen) <> 0 then
  begin
    SetLength(ExePath, BufLen);
    Result := True;
  end
  else
  begin
    ExePath := '';
    Result := False;
  end;
end;

function NormalizeExePath(const RawPath: String): String;
begin
  Result := Trim(RawPath);
  if (Length(Result) >= 2) and (Result[1] = '"') and (Result[Length(Result)] = '"') then
  begin
    Result := Trim(Copy(Result, 2, Length(Result) - 2));
  end;
end;

function NormalizeInstallDir(const RawDir: String): String;
begin
  Result := RemoveBackslashUnlessRoot(NormalizeExePath(RawDir));
  if (Length(Result) < 3) or ((Result[2] <> ':') and ((Result[1] <> '\') or (Result[2] <> '\'))) then
  begin
    Result := '';
  end;
end;

function GetTrustedPreviousInstallDir(): String;
var
  RawDir: String;
begin
  if PreviousInstallDirCaptured then
  begin
    Result := SavedPreviousInstallDir;
    Exit;
  end;

  Result := '';
  { Read A only from the trusted machine-wide (HKLM64) previous-install record; never HKCU/HKA. }
  if RegQueryStringValue(HKLM64, UNINSTALL_REG_KEY, 'Inno Setup: App Path', RawDir) then
  begin
    Result := NormalizeInstallDir(RawDir);
  end;
  if (Result = '') and RegQueryStringValue(HKLM64, UNINSTALL_REG_KEY, 'InstallLocation', RawDir) then
  begin
    Result := NormalizeInstallDir(RawDir);
  end;
  SavedPreviousInstallDir := Result;
  PreviousInstallDirCaptured := True;
end;

procedure AppendUniqueExePath(var Paths: TStringArray; const Candidate: String);
var
  I: Integer;
  Count: Integer;
begin
  if Candidate = '' then
    Exit;
  Count := GetArrayLength(Paths);
  for I := 0 to Count - 1 do
  begin
    if CompareText(Paths[I], Candidate) = 0 then
      Exit;
  end;
  SetArrayLength(Paths, Count + 1);
  Paths[Count] := Candidate;
end;

function MatchesTargetExePath(const ExePath: String; const TargetExePaths: TStringArray): Boolean;
var
  I: Integer;
begin
  Result := False;
  for I := 0 to GetArrayLength(TargetExePaths) - 1 do
  begin
    if (TargetExePaths[I] <> '') and (CompareText(ExePath, TargetExePaths[I]) = 0) then
    begin
      Result := True;
      Exit;
    end;
  end;
end;

function CloseMatchedUiWindows(
  const TargetExePaths: TStringArray;
  const WindowClass: String;
  const WindowTitle: String;
  const Msg: Cardinal;
  const MsgWParam: LongInt;
  const GracefulWaitMs: Integer;
  var ErrorMsg: String
): Boolean;
var
  HwndFound: HWND;
  PrevHwnd: HWND;
  Pid: Cardinal;
  ProcHandle: THandle;
  ExePath: String;
  MsgReply: Cardinal;
  Handles: THandleArray;
  HandleCount: Integer;
  I: Integer;
  PerHandleWait: Cardinal;
  WaitRc: Cardinal;
begin
  Result := True;
  HandleCount := 0;
  SetArrayLength(Handles, 32);

  PrevHwnd := 0;
  while True do
  begin
    HwndFound := FindWindowExW(0, PrevHwnd, WindowClass, WindowTitle);
    if HwndFound = 0 then
      Break;
    PrevHwnd := HwndFound;

    Pid := 0;
    GetWindowThreadProcessId(HwndFound, Pid);
    if Pid = 0 then
      Continue;

    ProcHandle := OpenProcess(
      PROCESS_QUERY_LIMITED_INFORMATION or SYNCHRONIZE or PROCESS_TERMINATE,
      0,
      Pid
    );
    if ProcHandle = 0 then
      Continue;

    // Only interact with processes whose executable path exactly matches {app}\gungnir_vpn.exe
    // or the trusted previous-installation directory's gungnir_vpn.exe (e.g. /DIR=B over A).
    if (not GetProcessImagePath(ProcHandle, ExePath)) or (not MatchesTargetExePath(ExePath, TargetExePaths)) then
    begin
      CloseHandle(ProcHandle);
      Continue;
    end;

    SendMessageTimeoutW(HwndFound, Msg, MsgWParam, 0, SMTO_ABORTIFHUNG, 2000, MsgReply);

    if HandleCount < GetArrayLength(Handles) then
    begin
      Handles[HandleCount] := ProcHandle;
      HandleCount := HandleCount + 1;
    end
    else
    begin
      CloseHandle(ProcHandle);
    end;
  end;

  for I := 0 to HandleCount - 1 do
  begin
    if GracefulWaitMs > 0 then
      PerHandleWait := Cardinal(GracefulWaitMs)
    else
      PerHandleWait := 0;

    WaitRc := WaitForSingleObject(Handles[I], PerHandleWait);
    if WaitRc <> WAIT_OBJECT_0 then
    begin
      { Graceful exit timed out (e.g., hung or legacy tray-preventClose build); force-close only this verified UI PID. }
      TerminateProcess(Handles[I], 1);
      WaitRc := WaitForSingleObject(Handles[I], 3000);
      if WaitRc <> WAIT_OBJECT_0 then
      begin
        ErrorMsg := 'Failed to terminate running {#MyAppName} UI process before updating files.';
        Result := False;
      end;
    end;
    CloseHandle(Handles[I]);
  end;
end;

function StopRunningUI(var ErrorMsg: String): Boolean;
var
  TargetExePaths: TStringArray;
  CurrentExePath: String;
  PrevInstallDir: String;
  PrevExePath: String;
  ExitMsg: Cardinal;
  I: Integer;
begin
  Result := True;
  ErrorMsg := '';
  SetArrayLength(TargetExePaths, 0);

  CurrentExePath := AddBackslash(ExpandConstant('{app}')) + '{#MyAppExeName}';
  AppendUniqueExePath(TargetExePaths, CurrentExePath);

  PrevInstallDir := GetTrustedPreviousInstallDir();
  if PrevInstallDir <> '' then
  begin
    PrevExePath := AddBackslash(PrevInstallDir) + '{#MyAppExeName}';
    AppendUniqueExePath(TargetExePaths, PrevExePath);
  end;

  ExitMsg := RegisterWindowMessageW(RUNNER_EXIT_MESSAGE_NAME);
  if ExitMsg <> 0 then
  begin
    if not CloseMatchedUiWindows(
      TargetExePaths,
      RUNNER_CONTROL_WINDOW_CLASS,
      RUNNER_CONTROL_WINDOW_TITLE,
      ExitMsg,
      RUNNER_CMD_EXIT,
      8000,
      ErrorMsg
    ) then
    begin
      Result := False;
      Exit;
    end;
  end;

  { Legacy fallback for older builds lacking ControlWindow (whose WM_CLOSE was blocked by preventClose). }
  if not CloseMatchedUiWindows(
    TargetExePaths,
    RUNNER_LEGACY_WINDOW_CLASS,
    RUNNER_LEGACY_WINDOW_TITLE,
    WM_CLOSE,
    0,
    1000,
    ErrorMsg
  ) then
  begin
    Result := False;
    Exit;
  end;

  for I := 0 to GetArrayLength(TargetExePaths) - 1 do
  begin
    if FileExists(TargetExePaths[I]) and (not WaitForFileUnlock(TargetExePaths[I], 9500)) then
    begin
      ErrorMsg := '{#MyAppName} UI (' + TargetExePaths[I] + ') is still running or locking files. Close it and retry.';
      Result := False;
      Exit;
    end;
  end;
end;

procedure ReleaseUiInstallLock();
begin
  if UiInstallMutex <> 0 then
  begin
    if UiInstallMutexOwned then
    begin
      ReleaseMutex(UiInstallMutex);
      UiInstallMutexOwned := False;
    end;
    CloseHandle(UiInstallMutex);
    UiInstallMutex := 0;
  end;
end;

function AcquireUiInstallLock(var ErrorMsg: String): Boolean;
var
  Attempt: Integer;
  LastErr: LongInt;
  WaitRc: Cardinal;
  Candidate: THandle;
begin
  Result := False;
  ErrorMsg := '';
  if (UiInstallMutex <> 0) and UiInstallMutexOwned then
  begin
    Result := True;
    Exit;
  end;

  ReleaseUiInstallLock();

  for Attempt := 1 to 10 do
  begin
    Candidate := CreateMutexW(0, 1, UI_SINGLE_INSTANCE_MUTEX_NAME);
    LastErr := DLLGetLastError;
    if Candidate <> 0 then
    begin
      if LastErr <> ERROR_ALREADY_EXISTS then
      begin
        UiInstallMutex := Candidate;
        UiInstallMutexOwned := True;
        Result := True;
        Exit;
      end;

      WaitRc := WaitForSingleObject(Candidate, 500);
      if (WaitRc = WAIT_OBJECT_0) or (WaitRc = WAIT_ABANDONED) then
      begin
        UiInstallMutex := Candidate;
        UiInstallMutexOwned := True;
        Result := True;
        Exit;
      end;
      CloseHandle(Candidate);
    end
    else if LastErr <> ERROR_ACCESS_DENIED then
    begin
      ErrorMsg := 'Failed to acquire {#MyAppName} UI update lock (error ' + IntToStr(LastErr) + ').';
      Exit;
    end;

    if not StopRunningUI(ErrorMsg) then
      Exit;
    Sleep(150);
  end;

  ErrorMsg := 'Another {#MyAppName} UI instance acquired the single-instance lock during update. Close it and retry.';
end;

function HasServiceState(const StateToken: String): Boolean;
var
  SysDir: String;
  ResultCode: Integer;
begin
  SysDir := ExpandConstant('{sys}');
  Result := Exec(
    SysDir + '\cmd.exe',
    '/c ""' + SysDir + '\sc.exe" query {#MyServiceName} | "' + SysDir + '\findstr.exe" /I /C:"' + StateToken + '" >nul"',
    '',
    SW_HIDE,
    ewWaitUntilTerminated,
    ResultCode
  ) and (ResultCode = 0);
end;

function QueryServiceExists(var QueryExitCode: Integer): Boolean;
var
  SysDir: String;
begin
  SysDir := ExpandConstant('{sys}');
  Result := Exec(
    SysDir + '\sc.exe',
    'query {#MyServiceName}',
    '',
    SW_HIDE,
    ewWaitUntilTerminated,
    QueryExitCode
  );
end;

function StopExistingService(var ErrorMsg: String): Boolean;
var
  SysDir: String;
  ResultCode: Integer;
  QueryCode: Integer;
  Attempts: Integer;
  Stopped: Boolean;
  DaemonPath: String;
  XrayPath: String;
  WintunPath: String;
begin
  Result := True;
  ErrorMsg := '';
  SysDir := ExpandConstant('{sys}');
  DaemonPath := AddBackslash(ExpandConstant('{app}')) + '{#MyDaemonExeName}';
  XrayPath := AddBackslash(ExpandConstant('{app}')) + 'bin\xray.exe';
  WintunPath := AddBackslash(ExpandConstant('{app}')) + 'bin\wintun.dll';

  if not QueryServiceExists(QueryCode) then
  begin
    ErrorMsg := 'Failed to query {#MyServiceDisplayName} service state via sc.exe.';
    Result := False;
    Exit;
  end;

  if QueryCode <> 1060 then
  begin
    if not HasServiceState('1  STOPPED') then
    begin
      if not Exec(SysDir + '\sc.exe', 'stop {#MyServiceName}', '', SW_HIDE, ewWaitUntilTerminated, ResultCode) then
      begin
        ErrorMsg := 'Failed to execute sc.exe stop {#MyServiceName}.';
        Result := False;
        Exit;
      end;
      { 0=ok, 1060=absent, 1061=already stop-pending, 1062=already stopped }
      if (ResultCode <> 0) and (ResultCode <> 1060) and (ResultCode <> 1061) and (ResultCode <> 1062) then
      begin
        ErrorMsg := 'Failed to stop {#MyServiceDisplayName} service (sc.exe exit code ' + IntToStr(ResultCode) + ').';
        Result := False;
        Exit;
      end;

      { Wait up to 25 seconds (> daemon 15s ShutdownTimeout) for SCM to report STOPPED. }
      Stopped := False;
      for Attempts := 1 to 100 do
      begin
        if HasServiceState('1  STOPPED') then
        begin
          Stopped := True;
          Break;
        end;
        Sleep(250);
      end;

      if not Stopped then
      begin
        ErrorMsg := 'Timed out waiting for {#MyServiceDisplayName} ({#MyServiceName}) to stop before replacing files.';
        Result := False;
        Exit;
      end;
    end;
  end;

  if (not WaitForFileUnlock(DaemonPath, 5000)) or
     (not WaitForFileUnlock(XrayPath, 5000)) or
     (not WaitForFileUnlock(WintunPath, 5000)) then
  begin
    ErrorMsg := '{#MyServiceDisplayName} binaries are still locked after service stop. Please retry installation.';
    Result := False;
    Exit;
  end;
end;

function ConfiguredServiceMatchesPath(const ExpectedDaemonPath: String; var ActualBinPath: String): Boolean;
var
  RawBinPath: String;
begin
  Result := False;
  ActualBinPath := '';
  if RegQueryStringValue(
    HKEY_LOCAL_MACHINE,
    'SYSTEM\CurrentControlSet\Services\{#MyServiceName}',
    'ImagePath',
    RawBinPath
  ) then
  begin
    ActualBinPath := NormalizeExePath(RawBinPath);
    Result := CompareText(ActualBinPath, ExpectedDaemonPath) = 0;
  end;
end;

function GetServiceStatusAndPid(var State: Cardinal; var Pid: Cardinal): Boolean;
var
  ScmHandle: THandle;
  SvcHandle: THandle;
  StatusBuf: String;
  BytesNeeded: Cardinal;
  I: Integer;
begin
  Result := False;
  State := 0;
  Pid := 0;

  ScmHandle := OpenSCManagerW(0, 0, SC_MANAGER_CONNECT);
  if ScmHandle = 0 then
    Exit;

  SvcHandle := OpenServiceW(ScmHandle, '{#MyServiceName}', SERVICE_QUERY_STATUS);
  if SvcHandle = 0 then
  begin
    CloseServiceHandle(ScmHandle);
    Exit;
  end;

  { SERVICE_STATUS_PROCESS is 9 DWORDs = 36 bytes = 18 UTF-16 code units. }
  SetLength(StatusBuf, 18);
  for I := 1 to 18 do
    StatusBuf[I] := #0;

  BytesNeeded := 0;
  if QueryServiceStatusEx(SvcHandle, SC_STATUS_PROCESS_INFO, StatusBuf, 36, BytesNeeded) <> 0 then
  begin
    State := Cardinal(Ord(StatusBuf[3])) or (Cardinal(Ord(StatusBuf[4])) shl 16);
    Pid := Cardinal(Ord(StatusBuf[15])) or (Cardinal(Ord(StatusBuf[16])) shl 16);
    Result := True;
  end;

  CloseServiceHandle(SvcHandle);
  CloseServiceHandle(ScmHandle);
end;

function IsServiceRunningExpectedBinary(const ExpectedDaemonPath: String; var ActualExePath: String): Boolean;
var
  State: Cardinal;
  Pid: Cardinal;
  ProcHandle: THandle;
begin
  Result := False;
  ActualExePath := '';

  if not GetServiceStatusAndPid(State, Pid) then
    Exit;

  if (State <> SERVICE_RUNNING) or (Pid = 0) then
    Exit;

  ProcHandle := OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION, 0, Pid);
  if ProcHandle = 0 then
    Exit;

  try
    if GetProcessImagePath(ProcHandle, ActualExePath) then
    begin
      Result := CompareText(ActualExePath, ExpectedDaemonPath) = 0;
    end;
  finally
    CloseHandle(ProcHandle);
  end;
end;

function ConfigureDaemonService(): Boolean;
var
  SysDir: String;
  QueryCode: Integer;
  ConfigCode: Integer;
  DaemonPath: String;
  ActualBinPath: String;
begin
  Result := False;
  DaemonVerificationFailed := False;
  DaemonFailureMessage := '';
  SysDir := ExpandConstant('{sys}');
  DaemonPath := AddBackslash(ExpandConstant('{app}')) + '{#MyDaemonExeName}';

  if (not QueryServiceExists(QueryCode)) or (QueryCode = 1060) then
  begin
    DaemonVerificationFailed := True;
    DaemonFailureMessage := 'Service {#MyServiceDisplayName} ({#MyServiceName}) was not registered during installation.';
    Log(DaemonFailureMessage);
    Exit;
  end;

  ConfigCode := -1;
  if not Exec(
    SysDir + '\sc.exe',
    'config {#MyServiceName} binPath= "\"' + DaemonPath + '\"" start= auto DisplayName= "{#MyServiceDisplayName}"',
    '',
    SW_HIDE,
    ewWaitUntilTerminated,
    ConfigCode
  ) then
  begin
    DaemonVerificationFailed := True;
    DaemonFailureMessage := 'Failed to execute sc.exe config for {#MyServiceDisplayName} ({#MyServiceName}).';
    Log(DaemonFailureMessage);
    Exit;
  end;

  if ConfigCode <> 0 then
  begin
    DaemonVerificationFailed := True;
    DaemonFailureMessage :=
      'Failed to update {#MyServiceDisplayName} ({#MyServiceName}) binary path ' +
      '(sc.exe config exit code ' + IntToStr(ConfigCode) + ').';
    Log(DaemonFailureMessage);
    Exit;
  end;

  if not ConfiguredServiceMatchesPath(DaemonPath, ActualBinPath) then
  begin
    DaemonVerificationFailed := True;
    DaemonFailureMessage :=
      'Service {#MyServiceDisplayName} ({#MyServiceName}) binary path mismatch after sc.exe config: ' +
      'expected "' + DaemonPath + '", got "' + ActualBinPath + '".';
    Log(DaemonFailureMessage);
    Exit;
  end;

  Result := True;
end;

function ShouldContinueServiceSetup(): Boolean;
begin
  Result := not DaemonVerificationFailed;
end;

function VerifyDaemonSelfTest(): Boolean;
var
  DaemonPath: String;
  XrayPath: String;
  SelfTestCode: Integer;
begin
  Result := False;
  if DaemonVerificationFailed then
    Exit;

  DaemonPath := AddBackslash(ExpandConstant('{app}')) + '{#MyDaemonExeName}';
  XrayPath := AddBackslash(ExpandConstant('{app}')) + 'bin\xray.exe';
  SelfTestCode := -1;

  if not Exec(
    DaemonPath,
    '--self-test --xray-bin "' + XrayPath + '"',
    '',
    SW_HIDE,
    ewWaitUntilTerminated,
    SelfTestCode
  ) then
  begin
    DaemonVerificationFailed := True;
    DaemonFailureMessage :=
      'Failed to execute {#MyServiceDisplayName} environment self-test ("' +
      DaemonPath + '" --self-test --xray-bin "' + XrayPath + '"). ' +
      'Please verify installation files and check Windows Event Viewer or %ProgramData%\Gungnir VPN\logs\gungnir-daemon.log.';
    Log(DaemonFailureMessage);
    Exit;
  end;

  if SelfTestCode <> 0 then
  begin
    DaemonVerificationFailed := True;
    DaemonFailureMessage :=
      '{#MyServiceDisplayName} environment self-test failed (--self-test exit code ' +
      IntToStr(SelfTestCode) + ') for "' + DaemonPath + '" and "' + XrayPath + '". ' +
      'Ensure bin\xray.exe and bin\wintun.dll are co-located and loopback ports are available. ' +
      'Please check Windows Event Viewer or %ProgramData%\Gungnir VPN\logs\gungnir-daemon.log.';
    Log(DaemonFailureMessage);
    Exit;
  end;

  Result := True;
end;

function ShouldStartDaemonService(): Boolean;
begin
  Result := ShouldContinueServiceSetup() and VerifyDaemonSelfTest();
end;

procedure VerifyAndEnsureDaemonRunning();
var
  SysDir: String;
  QueryCode: Integer;
  StartCode: Integer;
  SelfTestCode: Integer;
  Attempts: Integer;
  MismatchCount: Integer;
  StartRetried: Boolean;
  RunningStable: Boolean;
  DaemonPath: String;
  XrayPath: String;
  ActualBinPath: String;
  ObservedExePath: String;
  MismatchExePath: String;
  DetailMsg: String;
begin
  SysDir := ExpandConstant('{sys}');
  DaemonPath := AddBackslash(ExpandConstant('{app}')) + '{#MyDaemonExeName}';
  XrayPath := AddBackslash(ExpandConstant('{app}')) + 'bin\xray.exe';

  if DaemonVerificationFailed then
  begin
    if DaemonFailureMessage = '' then
      DaemonFailureMessage := 'Service {#MyServiceDisplayName} ({#MyServiceName}) configuration failed.';
    Log(DaemonFailureMessage);
    SuppressibleMsgBox(DaemonFailureMessage, mbCriticalError, MB_OK, IDOK);
    Exit;
  end;

  if (not QueryServiceExists(QueryCode)) or (QueryCode = 1060) then
  begin
    DaemonVerificationFailed := True;
    DetailMsg := 'Service {#MyServiceDisplayName} ({#MyServiceName}) was not registered during installation.';
    Log(DetailMsg);
    SuppressibleMsgBox(DetailMsg, mbCriticalError, MB_OK, IDOK);
    Exit;
  end;

  if not ConfiguredServiceMatchesPath(DaemonPath, ActualBinPath) then
  begin
    DaemonVerificationFailed := True;
    DetailMsg :=
      'Service {#MyServiceDisplayName} ({#MyServiceName}) binary path mismatch: ' +
      'expected "' + DaemonPath + '", got "' + ActualBinPath + '".';
    Log(DetailMsg);
    SuppressibleMsgBox(DetailMsg, mbCriticalError, MB_OK, IDOK);
    Exit;
  end;

  StartRetried := False;
  RunningStable := False;
  MismatchCount := 0;
  MismatchExePath := '';
  for Attempts := 1 to 80 do
  begin
    if HasServiceState('4  RUNNING') then
    begin
      if IsServiceRunningExpectedBinary(DaemonPath, ObservedExePath) then
      begin
        MismatchCount := 0;
        Sleep(400);
        if HasServiceState('4  RUNNING') and IsServiceRunningExpectedBinary(DaemonPath, ObservedExePath) then
        begin
          RunningStable := True;
          Break;
        end;
      end
      else
      begin
        if ObservedExePath <> '' then
        begin
          MismatchExePath := ObservedExePath;
          MismatchCount := MismatchCount + 1;
          Log('Running daemon path mismatch: expected "' + DaemonPath + '", got "' + ObservedExePath + '"');
          if MismatchCount >= 4 then
            Break;
        end;
      end;
    end
    else if HasServiceState('1  STOPPED') and (not StartRetried) then
    begin
      StartRetried := True;
      Exec(SysDir + '\sc.exe', 'start {#MyServiceName}', '', SW_HIDE, ewWaitUntilTerminated, StartCode);
      Log('Retried sc.exe start {#MyServiceName}, exit code=' + IntToStr(StartCode));
    end;

    Sleep(250);
  end;

  if not RunningStable then
  begin
    DaemonVerificationFailed := True;
    SelfTestCode := -1;
    if not Exec(DaemonPath, '--self-test --xray-bin "' + XrayPath + '"', '', SW_HIDE, ewWaitUntilTerminated, SelfTestCode) then
      SelfTestCode := -1;
    if MismatchExePath <> '' then
      DetailMsg :=
        'Service {#MyServiceDisplayName} ({#MyServiceName}) is running unexpected binary "' +
        MismatchExePath + '" instead of "' + DaemonPath + '" (--self-test exit code ' +
        IntToStr(SelfTestCode) + ').'
    else
      DetailMsg :=
        'Updated {#MyServiceDisplayName} ({#MyServiceName}) failed to reach RUNNING state for "' +
        DaemonPath + '" (--self-test exit code ' + IntToStr(SelfTestCode) + '). ' +
        'Please check Windows Event Viewer or %ProgramData%\Gungnir VPN\logs\gungnir-daemon.log.';
    Log(DetailMsg);
    SuppressibleMsgBox(DetailMsg, mbCriticalError, MB_OK, IDOK);
  end;
end;

function DrainWaitingUiAfterLockRelease(var ErrorMsg: String): Boolean;
var
  Attempt: Integer;
  ProbeHandle: THandle;
  LastErr: LongInt;
begin
  Result := False;
  ErrorMsg := '';

  { Give any old UI already blocked on UI_SINGLE_INSTANCE_MUTEX_NAME time to wake up and claim it,
    then close it via StopRunningUI (using saved A + B) until the mutex is gone. }
  for Attempt := 1 to 10 do
  begin
    Sleep(150);
    if not StopRunningUI(ErrorMsg) then
      Exit;

    ProbeHandle := OpenMutexW(SYNCHRONIZE, 0, UI_SINGLE_INSTANCE_MUTEX_NAME);
    LastErr := DLLGetLastError;
    if ProbeHandle <> 0 then
    begin
      CloseHandle(ProbeHandle);
    end
    else if LastErr = ERROR_FILE_NOT_FOUND then
    begin
      Result := True;
      Exit;
    end;
  end;

  ErrorMsg := 'Another {#MyAppName} UI instance acquired the single-instance lock during post-install handoff. Close it and retry.';
end;

function ShouldLaunchUiAfterInstall(): Boolean;
var
  ErrMsg: String;
begin
  Result := not DaemonVerificationFailed;
  if UiStopFailed then
    Result := False;
  if Result then
  begin
    { Close any legacy UI from A or B before releasing the mutex for B. }
    if not StopRunningUI(ErrMsg) then
    begin
      UiStopFailed := True;
      Result := False;
      Log('Pre-launch UI stop error: ' + ErrMsg);
      SuppressibleMsgBox(ErrMsg, mbCriticalError, MB_OK, IDOK);
      ReleaseUiInstallLock();
      Exit;
    end;
    ReleaseUiInstallLock();
    if not DrainWaitingUiAfterLockRelease(ErrMsg) then
    begin
      UiStopFailed := True;
      Result := False;
      Log('Pre-launch UI lock drain error: ' + ErrMsg);
      SuppressibleMsgBox(ErrMsg, mbCriticalError, MB_OK, IDOK);
    end;
  end
  else
  begin
    ReleaseUiInstallLock();
  end;
end;

function GetCustomSetupExitCode: Integer;
begin
  Result := 0;
  if DaemonVerificationFailed then
    Result := 1
  else if UiStopFailed then
    Result := 1;
end;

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

function InitializeSetup(): Boolean;
begin
  PreviousInstallDirCaptured := False;
  SavedPreviousInstallDir := '';
  UiStopFailed := False;
  PostInstallReached := False;
  { Capture trusted previous install path A before Inno Setup overwrites HKLM with /DIR=B. }
  GetTrustedPreviousInstallDir();
  Result := True;
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  ErrMsg: String;
begin
  Result := '';
  DaemonVerificationFailed := False;
  DaemonFailureMessage := '';
  UiStopFailed := False;
  PostInstallReached := False;
  GetTrustedPreviousInstallDir();
  if not StopRunningUI(ErrMsg) then
  begin
    Result := ErrMsg;
    Exit;
  end;
  if not AcquireUiInstallLock(ErrMsg) then
  begin
    Result := ErrMsg;
    Exit;
  end;
  if not StopExistingService(ErrMsg) then
  begin
    ReleaseUiInstallLock();
    Result := ErrMsg;
    Exit;
  end;
  { Re-check both A and B after service stop (accounts for legacy UI builds without mutex lock during STOP_PENDING). }
  if not StopRunningUI(ErrMsg) then
  begin
    ReleaseUiInstallLock();
    Result := ErrMsg;
    Exit;
  end;
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  ErrMsg: String;
begin
  if CurStep = ssPostInstall then
  begin
    PostInstallReached := True;
    VerifyAndEnsureDaemonRunning();
    RefreshShellIconCache();
    if not StopRunningUI(ErrMsg) then
    begin
      UiStopFailed := True;
      Log('Post-install UI stop error: ' + ErrMsg);
      if not DaemonVerificationFailed then
        SuppressibleMsgBox(ErrMsg, mbCriticalError, MB_OK, IDOK);
    end;
  end;
end;

procedure DeinitializeSetup();
var
  ErrMsg: String;
  HadInstallLock: Boolean;
begin
  HadInstallLock := UiInstallMutex <> 0;
  ReleaseUiInstallLock();
  if PostInstallReached and HadInstallLock then
  begin
    if not DrainWaitingUiAfterLockRelease(ErrMsg) then
    begin
      UiStopFailed := True;
      Log('Deinitialize UI stop error: ' + ErrMsg);
    end;
  end;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  ErrMsg: String;
begin
  if CurUninstallStep = usUninstall then
  begin
    if not StopRunningUI(ErrMsg) then
    begin
      Log('Uninstall UI stop error: ' + ErrMsg);
      SuppressibleMsgBox(ErrMsg, mbError, MB_OK, IDOK);
    end;
    if not StopExistingService(ErrMsg) then
    begin
      Log('Uninstall service stop error: ' + ErrMsg);
      SuppressibleMsgBox(ErrMsg, mbError, MB_OK, IDOK);
    end;
  end;
end;

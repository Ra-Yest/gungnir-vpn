#include "single_instance.h"

#include <windows.h>
#include <sddl.h>

#include <atomic>
#include <cstdio>
#include <cstring>
#include <string>
#include <thread>
#include <vector>

namespace {

int g_failures = 0;

void Check(bool condition, const char* expr, int line) {
  if (!condition) {
    std::fprintf(stderr, "FAIL line %d: %s\n", line, expr);
    ++g_failures;
  }
}

#define EXPECT_TRUE(cond) Check((cond), #cond, __LINE__)

SingleInstanceGuard::Names MakeTestNames(const std::wstring& suffix) {
  SingleInstanceGuard::Names names;
  names.mutex_name = L"Local\\GungnirVPN.Test.Mutex." + suffix;
  names.ready_event_name = L"Local\\GungnirVPN.Test.Ready." + suffix;
  names.control_window_class = L"GungnirVPN.Test.ControlWindow." + suffix;
  names.control_window_title = L"GungnirVPN.Test.ControlWindow." + suffix;
  names.activate_message_name = L"GungnirVPN.Test.Activate." + suffix;
  names.exit_message_name = L"GungnirVPN.Test.Exit." + suffix;
  return names;
}

void PumpMessagesUntil(const std::atomic<bool>& stop_flag,
                       DWORD timeout_ms = 5000) {
  const ULONGLONG start = ::GetTickCount64();
  while (!stop_flag.load()) {
    MSG msg{};
    while (::PeekMessageW(&msg, nullptr, 0, 0, PM_REMOVE)) {
      if (msg.message == WM_QUIT) {
        return;
      }
      ::TranslateMessage(&msg);
      ::DispatchMessageW(&msg);
    }
    if (::GetTickCount64() - start >= timeout_ms) {
      return;
    }
    ::Sleep(10);
  }
}

void TestDefaultNamesUseLocalSessionNamespace() {
  SingleInstanceGuard::Names defaults;
  EXPECT_TRUE(defaults.mutex_name.rfind(L"Local\\", 0) == 0);
  EXPECT_TRUE(defaults.ready_event_name.rfind(L"Local\\", 0) == 0);
}

void TestPrimarySecondaryAndMinimizedSuppression() {
  const auto names = MakeTestNames(L"Basic");
  std::atomic<bool> ready{false};
  std::atomic<bool> stop{false};
  std::atomic<int> activate_count{0};
  std::atomic<int> exit_count{0};

  std::thread primary_thread([&]() {
    SingleInstanceGuard primary(names);
    primary.SetCallbacks([&]() { activate_count.fetch_add(1); },
                         [&]() { exit_count.fetch_add(1); });
    const auto res = primary.AcquireOrNotify(false, 3000);
    EXPECT_TRUE(res == SingleInstanceAcquireResult::kPrimary);
    EXPECT_TRUE(primary.control_hwnd() != nullptr);
    ready.store(true);

    PumpMessagesUntil(stop);
    primary.Release();
  });

  while (!ready.load()) {
    ::Sleep(5);
  }

  // Normal relaunch activates primary window.
  {
    SingleInstanceGuard secondary(names);
    const auto res = secondary.AcquireOrNotify(false, 3000);
    EXPECT_TRUE(res == SingleInstanceAcquireResult::kSecondaryHandled);
  }
  EXPECT_TRUE(activate_count.load() == 1);

  // --minimized relaunch pings primary without restoring window.
  {
    SingleInstanceGuard minimized(names);
    const auto res = minimized.AcquireOrNotify(true, 3000);
    EXPECT_TRUE(res == SingleInstanceAcquireResult::kSecondaryHandled);
  }
  EXPECT_TRUE(activate_count.load() == 1);

  // Installer exit message triggers on_exit and marks shutting_down.
  const HWND ctrl = ::FindWindowExW(nullptr, nullptr,
                                    names.control_window_class.c_str(),
                                    names.control_window_title.c_str());
  EXPECT_TRUE(ctrl != nullptr);
  const UINT exit_msg =
      ::RegisterWindowMessageW(names.exit_message_name.c_str());
  DWORD_PTR reply = 0;
  const LRESULT sent = ::SendMessageTimeoutW(
      ctrl, exit_msg, SingleInstanceGuard::kCmdExit, 0,
      SMTO_ABORTIFHUNG | SMTO_NORMAL, 2000, &reply);
  EXPECT_TRUE(sent != 0);
  EXPECT_TRUE(reply == SingleInstanceGuard::kReplyAccepted);
  EXPECT_TRUE(exit_count.load() == 1);

  // Subsequent activation during shutdown returns kReplyShuttingDown.
  const UINT act_msg =
      ::RegisterWindowMessageW(names.activate_message_name.c_str());
  DWORD_PTR act_reply = 0;
  const LRESULT act_sent = ::SendMessageTimeoutW(
      ctrl, act_msg, SingleInstanceGuard::kCmdActivate, 0,
      SMTO_ABORTIFHUNG | SMTO_NORMAL, 2000, &act_reply);
  EXPECT_TRUE(act_sent != 0);
  EXPECT_TRUE(act_reply == SingleInstanceGuard::kReplyShuttingDown);

  stop.store(true);
  primary_thread.join();
}

void TestStartupRaceWaitsForReadyAndActivates() {
  const auto names = MakeTestNames(L"StartupRace");
  // Hold the ready event nonsignaled briefly while primary initializes.
  HANDLE mutex_before_ready =
      ::CreateMutexW(nullptr, FALSE, names.mutex_name.c_str());
  EXPECT_TRUE(mutex_before_ready != nullptr);
  ::CloseHandle(mutex_before_ready);

  std::atomic<bool> primary_acquired{false};
  std::atomic<bool> stop{false};
  std::atomic<int> activate_count{0};

  std::thread primary_thread([&]() {
    SingleInstanceGuard primary(names);
    primary.SetCallbacks([&]() { activate_count.fetch_add(1); }, [&]() {});
    const auto res = primary.AcquireOrNotify(false, 4000);
    EXPECT_TRUE(res == SingleInstanceAcquireResult::kPrimary);
    primary_acquired.store(true);
    // Simulate FlutterWindow::OnCreate delay before entering GetMessage loop.
    ::Sleep(180);
    PumpMessagesUntil(stop);
    primary.Release();
  });

  while (!primary_acquired.load()) {
    ::Sleep(1);
  }

  SingleInstanceGuard racing_secondary(names);
  const auto sec_res = racing_secondary.AcquireOrNotify(false, 4000);
  EXPECT_TRUE(sec_res == SingleInstanceAcquireResult::kSecondaryHandled);
  EXPECT_TRUE(activate_count.load() == 1);

  stop.store(true);
  primary_thread.join();
}

void TestShutdownRaceHandoffBecomesNewPrimary() {
  const auto names = MakeTestNames(L"ShutdownHandoff");
  std::atomic<bool> ready{false};
  std::atomic<int> activate_count{0};

  std::thread primary_thread([&]() {
    SingleInstanceGuard primary(names);
    primary.SetCallbacks([&]() { activate_count.fetch_add(1); }, [&]() {});
    const auto res = primary.AcquireOrNotify(false, 3000);
    EXPECT_TRUE(res == SingleInstanceAcquireResult::kPrimary);
    ready.store(true);

    // Begin shutdown and release after 150ms while secondary is racing.
    ::Sleep(40);
    primary.BeginShutdown();
    const ULONGLONG start = ::GetTickCount64();
    while (::GetTickCount64() - start < 150) {
      MSG msg{};
      while (::PeekMessageW(&msg, nullptr, 0, 0, PM_REMOVE)) {
        ::TranslateMessage(&msg);
        ::DispatchMessageW(&msg);
      }
      ::Sleep(10);
    }
    primary.Release();
  });

  while (!ready.load()) {
    ::Sleep(5);
  }
  ::Sleep(60);

  SingleInstanceGuard handoff(names);
  const auto res = handoff.AcquireOrNotify(false, 4000);
  EXPECT_TRUE(res == SingleInstanceAcquireResult::kPrimary);
  EXPECT_TRUE(handoff.is_primary());
  EXPECT_TRUE(activate_count.load() == 0);
  handoff.Release();

  primary_thread.join();
}

std::wstring GetCurrentUserSidString() {
  HANDLE tok = nullptr;
  if (!::OpenProcessToken(::GetCurrentProcess(), TOKEN_QUERY, &tok)) {
    return L"";
  }
  DWORD len = 0;
  ::GetTokenInformation(tok, TokenUser, nullptr, 0, &len);
  std::vector<BYTE> buf(len);
  std::wstring sid;
  if (len > 0 &&
      ::GetTokenInformation(tok, TokenUser, buf.data(), len, &len)) {
    LPWSTR sid_str = nullptr;
    const auto* tu = reinterpret_cast<const TOKEN_USER*>(buf.data());
    if (::ConvertSidToStringSidW(tu->User.Sid, &sid_str)) {
      sid = sid_str;
      ::LocalFree(sid_str);
    }
  }
  ::CloseHandle(tok);
  return sid;
}

struct ScopedTestSd {
  PSECURITY_DESCRIPTOR sd = nullptr;
  SECURITY_ATTRIBUTES sa{};

  explicit ScopedTestSd(const std::wstring& sddl) {
    if (::ConvertStringSecurityDescriptorToSecurityDescriptorW(
            sddl.c_str(), SDDL_REVISION_1, &sd, nullptr)) {
      sa.nLength = sizeof(SECURITY_ATTRIBUTES);
      sa.lpSecurityDescriptor = sd;
      sa.bInheritHandle = FALSE;
    }
  }
  ~ScopedTestSd() {
    if (sd != nullptr) {
      ::LocalFree(sd);
    }
  }
  SECURITY_ATTRIBUTES* get() { return sd != nullptr ? &sa : nullptr; }
};

int RunLowIntegritySecondaryChild(const std::wstring& suffix) {
  const auto names = MakeTestNames(suffix);

  // Verify MIC/DACL still denies write/modify/ACL operations from Low IL.
  HANDLE m_all = ::CreateMutexW(nullptr, TRUE, names.mutex_name.c_str());
  EXPECT_TRUE(m_all == nullptr && ::GetLastError() == ERROR_ACCESS_DENIED);
  if (m_all != nullptr) {
    ::CloseHandle(m_all);
  }

  for (DWORD access :
       {static_cast<DWORD>(MUTEX_MODIFY_STATE),
        static_cast<DWORD>(WRITE_DAC),
        static_cast<DWORD>(DELETE)}) {
    HANDLE mh = ::OpenMutexW(access, FALSE, names.mutex_name.c_str());
    EXPECT_TRUE(mh == nullptr && ::GetLastError() == ERROR_ACCESS_DENIED);
    if (mh != nullptr) {
      ::CloseHandle(mh);
    }
  }

  HANDLE e_all =
      ::CreateEventW(nullptr, TRUE, FALSE, names.ready_event_name.c_str());
  EXPECT_TRUE(e_all == nullptr && ::GetLastError() == ERROR_ACCESS_DENIED);
  if (e_all != nullptr) {
    ::CloseHandle(e_all);
  }

  for (DWORD access :
       {static_cast<DWORD>(EVENT_MODIFY_STATE),
        static_cast<DWORD>(WRITE_DAC),
        static_cast<DWORD>(DELETE)}) {
    HANDLE eh = ::OpenEventW(access, FALSE, names.ready_event_name.c_str());
    EXPECT_TRUE(eh == nullptr && ::GetLastError() == ERROR_ACCESS_DENIED);
    if (eh != nullptr) {
      ::CloseHandle(eh);
    }
  }

  // Verify exit_message_ remains blocked across UIPI from Low IL.
  const HWND ctrl = ::FindWindowExW(nullptr, nullptr,
                                    names.control_window_class.c_str(),
                                    names.control_window_title.c_str());
  EXPECT_TRUE(ctrl != nullptr);
  const UINT exit_msg =
      ::RegisterWindowMessageW(names.exit_message_name.c_str());
  DWORD_PTR exit_reply = 0;
  const LRESULT exit_sent = ::SendMessageTimeoutW(
      ctrl, exit_msg, SingleInstanceGuard::kCmdExit, 0,
      SMTO_ABORTIFHUNG | SMTO_NORMAL, 1000, &exit_reply);
  EXPECT_TRUE(exit_sent == 0);

  // Normal secondary launch from lower IL must succeed and activate primary.
  {
    SingleInstanceGuard secondary(names);
    const auto res = secondary.AcquireOrNotify(false, 4000);
    EXPECT_TRUE(res == SingleInstanceAcquireResult::kSecondaryHandled);
  }

  // Minimized secondary ping from lower IL must also succeed cleanly.
  {
    SingleInstanceGuard minimized(names);
    const auto res = minimized.AcquireOrNotify(true, 4000);
    EXPECT_TRUE(res == SingleInstanceAcquireResult::kSecondaryHandled);
  }

  return g_failures == 0 ? 0 : 1;
}

void TestLowIntegritySecondaryActivatesPrimaryWithoutWeakeningProtection() {
  const std::wstring suffix = L"CrossIL";
  const auto names = MakeTestNames(suffix);
  std::atomic<bool> ready{false};
  std::atomic<bool> stop{false};
  std::atomic<int> activate_count{0};
  std::atomic<int> exit_count{0};

  std::thread primary_thread([&]() {
    SingleInstanceGuard primary(names);
    primary.SetCallbacks([&]() { activate_count.fetch_add(1); },
                         [&]() { exit_count.fetch_add(1); });
    const auto res = primary.AcquireOrNotify(false, 3000);
    EXPECT_TRUE(res == SingleInstanceAcquireResult::kPrimary);
    ready.store(true);
    PumpMessagesUntil(stop, 10000);
    primary.Release();
  });

  while (!ready.load()) {
    ::Sleep(5);
  }

  HANDLE proc_token = nullptr;
  EXPECT_TRUE(::OpenProcessToken(::GetCurrentProcess(),
                                 TOKEN_DUPLICATE | TOKEN_QUERY |
                                     TOKEN_ADJUST_DEFAULT | TOKEN_ASSIGN_PRIMARY,
                                 &proc_token));
  HANDLE low_token = nullptr;
  EXPECT_TRUE(::DuplicateTokenEx(proc_token, MAXIMUM_ALLOWED, nullptr,
                                 SecurityImpersonation, TokenPrimary,
                                 &low_token));
  PSID low_il_sid = nullptr;
  EXPECT_TRUE(::ConvertStringSidToSidW(L"S-1-16-4096", &low_il_sid));
  if (low_token != nullptr && low_il_sid != nullptr) {
    TOKEN_MANDATORY_LABEL tml{};
    tml.Label.Attributes = SE_GROUP_INTEGRITY;
    tml.Label.Sid = low_il_sid;
    EXPECT_TRUE(::SetTokenInformation(
        low_token, TokenIntegrityLevel, &tml,
        sizeof(tml) + ::GetLengthSid(low_il_sid)));

    wchar_t exe_path[MAX_PATH] = {};
    const DWORD exe_len = ::GetModuleFileNameW(nullptr, exe_path, MAX_PATH);
    EXPECT_TRUE(exe_len > 0 && exe_len < MAX_PATH);
    std::wstring cmd =
        L"\"" + std::wstring(exe_path) + L"\" --low-il-secondary " + suffix;
    STARTUPINFOW si{};
    si.cb = sizeof(si);
    PROCESS_INFORMATION pi{};
    const BOOL launched = ::CreateProcessAsUserW(
        low_token, nullptr, &cmd[0], nullptr, nullptr, FALSE, 0, nullptr,
        nullptr, &si, &pi);
    EXPECT_TRUE(launched != FALSE);
    if (launched) {
      EXPECT_TRUE(::WaitForSingleObject(pi.hProcess, 10000) == WAIT_OBJECT_0);
      DWORD child_exit = 1;
      EXPECT_TRUE(::GetExitCodeProcess(pi.hProcess, &child_exit) != FALSE);
      EXPECT_TRUE(child_exit == 0);
      ::CloseHandle(pi.hProcess);
      ::CloseHandle(pi.hThread);
    }
  }
  if (low_il_sid != nullptr) {
    ::LocalFree(low_il_sid);
  }
  if (low_token != nullptr) {
    ::CloseHandle(low_token);
  }
  if (proc_token != nullptr) {
    ::CloseHandle(proc_token);
  }

  EXPECT_TRUE(activate_count.load() == 1);
  EXPECT_TRUE(exit_count.load() == 0);

  stop.store(true);
  primary_thread.join();
}

void TestAccessDeniedMutexAndEventSimulationActivatesPrimary() {
  const std::wstring user_sid = GetCurrentUserSidString();
  EXPECT_TRUE(!user_sid.empty());

  const auto ctrl_names = MakeTestNames(L"AccessDeniedCtrl");
  std::atomic<bool> ready{false};
  std::atomic<bool> stop{false};
  std::atomic<int> activate_count{0};

  std::thread primary_thread([&]() {
    SingleInstanceGuard primary(ctrl_names);
    primary.SetCallbacks([&]() { activate_count.fetch_add(1); }, [&]() {});
    const auto res = primary.AcquireOrNotify(false, 3000);
    EXPECT_TRUE(res == SingleInstanceAcquireResult::kPrimary);
    ready.store(true);
    PumpMessagesUntil(stop, 10000);
    primary.Release();
  });

  while (!ready.load()) {
    ::Sleep(5);
  }

  // Helper to hold a kernel mutex/event on a background thread so mutex
  // thread-affinity does not treat the test main thread as the owner.
  auto run_with_held_sync_objects =
      [&](const std::wstring& mutex_name, SECURITY_ATTRIBUTES* mutex_sa,
          const std::wstring& event_name, SECURITY_ATTRIBUTES* event_sa,
          bool event_initial_state, const std::function<void()>& body) {
        std::atomic<bool> objects_ready{false};
        std::atomic<bool> release_objects{false};
        std::thread holder([&]() {
          HANDLE m = ::CreateMutexW(mutex_sa, TRUE, mutex_name.c_str());
          HANDLE e = ::CreateEventW(event_sa, TRUE,
                                    event_initial_state ? TRUE : FALSE,
                                    event_name.c_str());
          EXPECT_TRUE(m != nullptr);
          EXPECT_TRUE(e != nullptr);
          objects_ready.store(true);
          while (!release_objects.load()) {
            ::Sleep(5);
          }
          if (e != nullptr) {
            ::CloseHandle(e);
          }
          if (m != nullptr) {
            ::ReleaseMutex(m);
            ::CloseHandle(m);
          }
        });
        while (!objects_ready.load()) {
          ::Sleep(2);
        }
        body();
        release_objects.store(true);
        holder.join();
      };

  // Case A: Both CreateMutexW and OpenMutexW(SYNCHRONIZE) fail with
  // ERROR_ACCESS_DENIED; secondary must activate via control window fallback.
  {
    ScopedTestSd deny_user_sd(L"D:(D;;GA;;;" + user_sid + L")(A;;GA;;;SY)");
    EXPECT_TRUE(deny_user_sd.get() != nullptr);

    auto names = ctrl_names;
    names.mutex_name = L"Local\\GungnirVPN.Test.DeniedMutex";
    names.ready_event_name = L"Local\\GungnirVPN.Test.DeniedReady";
    run_with_held_sync_objects(
        names.mutex_name, deny_user_sd.get(), names.ready_event_name,
        deny_user_sd.get(), true, [&]() {
          SingleInstanceGuard secondary(names);
          const auto res = secondary.AcquireOrNotify(false, 3000);
          EXPECT_TRUE(res == SingleInstanceAcquireResult::kSecondaryHandled);
          EXPECT_TRUE(activate_count.load() == 1);
        });
  }

  // Case B: SYNCHRONIZE-only mutex succeeds, while ready_event_ returns
  // ERROR_ACCESS_DENIED; secondary must still activate primary.
  {
    ScopedTestSd sync_only_sd(
        L"D:(A;;GA;;;SY)(A;;0x00100000;;;" + user_sid + L")");
    ScopedTestSd deny_user_sd(L"D:(D;;GA;;;" + user_sid + L")(A;;GA;;;SY)");
    EXPECT_TRUE(sync_only_sd.get() != nullptr);
    EXPECT_TRUE(deny_user_sd.get() != nullptr);

    auto names = ctrl_names;
    names.mutex_name = L"Local\\GungnirVPN.Test.SyncOnlyMutexB";
    names.ready_event_name = L"Local\\GungnirVPN.Test.DeniedEventB";
    run_with_held_sync_objects(
        names.mutex_name, sync_only_sd.get(), names.ready_event_name,
        deny_user_sd.get(), true, [&]() {
          SingleInstanceGuard secondary(names);
          const auto res = secondary.AcquireOrNotify(false, 3000);
          EXPECT_TRUE(res == SingleInstanceAcquireResult::kSecondaryHandled);
          EXPECT_TRUE(activate_count.load() == 2);
        });
  }

  // Case C: Elevated-style SYNCHRONIZE-only DACL on both mutex and ready event
  // denies CreateMutexW/CreateEventW (MUTEX_ALL_ACCESS/EVENT_ALL_ACCESS) and
  // OpenEventW(EVENT_MODIFY_STATE), while minimal-rights Open*(SYNCHRONIZE)
  // activates primary.
  {
    ScopedTestSd sync_only_sd(
        L"D:(A;;GA;;;SY)(A;;0x00100000;;;" + user_sid + L")");
    EXPECT_TRUE(sync_only_sd.get() != nullptr);

    auto names = ctrl_names;
    names.mutex_name = L"Local\\GungnirVPN.Test.SyncOnlyMutexC";
    names.ready_event_name = L"Local\\GungnirVPN.Test.SyncOnlyEventC";
    run_with_held_sync_objects(
        names.mutex_name, sync_only_sd.get(), names.ready_event_name,
        sync_only_sd.get(), true, [&]() {
          HANDLE mod_ev = ::OpenEventW(EVENT_MODIFY_STATE, FALSE,
                                       names.ready_event_name.c_str());
          EXPECT_TRUE(mod_ev == nullptr &&
                      ::GetLastError() == ERROR_ACCESS_DENIED);
          if (mod_ev != nullptr) {
            ::CloseHandle(mod_ev);
          }

          SingleInstanceGuard secondary(names);
          const auto res = secondary.AcquireOrNotify(false, 3000);
          EXPECT_TRUE(res == SingleInstanceAcquireResult::kSecondaryHandled);
          EXPECT_TRUE(activate_count.load() == 3);
        });
  }

  stop.store(true);
  primary_thread.join();
}

void TestControlWindowIgnoresWmCloseAndStillActivates() {
  const auto names = MakeTestNames(L"IgnoreWmClose");
  std::atomic<bool> ready{false};
  std::atomic<bool> stop{false};
  std::atomic<int> activate_count{0};

  std::thread primary_thread([&]() {
    SingleInstanceGuard primary(names);
    primary.SetCallbacks([&]() { activate_count.fetch_add(1); }, [&]() {});
    const auto res = primary.AcquireOrNotify(false, 3000);
    EXPECT_TRUE(res == SingleInstanceAcquireResult::kPrimary);
    EXPECT_TRUE(primary.control_hwnd() != nullptr);
    ready.store(true);

    PumpMessagesUntil(stop, 10000);
    primary.Release();
  });

  while (!ready.load()) {
    ::Sleep(5);
  }

  const HWND ctrl = ::FindWindowExW(nullptr, nullptr,
                                    names.control_window_class.c_str(),
                                    names.control_window_title.c_str());
  EXPECT_TRUE(ctrl != nullptr);

  DWORD_PTR close_reply = 1;
  const LRESULT close_sent = ::SendMessageTimeoutW(
      ctrl, WM_CLOSE, 0, 0, SMTO_ABORTIFHUNG | SMTO_NORMAL, 2000, &close_reply);
  EXPECT_TRUE(close_sent != 0);
  EXPECT_TRUE(close_reply == 0);
  EXPECT_TRUE(::IsWindow(ctrl) != FALSE);
  EXPECT_TRUE(::FindWindowExW(nullptr, nullptr,
                              names.control_window_class.c_str(),
                              names.control_window_title.c_str()) == ctrl);

  {
    SingleInstanceGuard secondary(names);
    const auto res = secondary.AcquireOrNotify(false, 3000);
    EXPECT_TRUE(res == SingleInstanceAcquireResult::kSecondaryHandled);
  }
  EXPECT_TRUE(activate_count.load() == 1);

  stop.store(true);
  primary_thread.join();
}

void TestExternalInstallerMutexBlocksRestartUntilReleased() {
  const auto names = MakeTestNames(L"InstallerMutexLock");
  std::atomic<bool> lock_acquired{false};
  std::atomic<bool> release_lock{false};
  std::atomic<bool> holder_done{false};

  // Hold the single-instance mutex on a dedicated thread to simulate the
  // installer blocking UI restarts during service STOP_PENDING and file copy.
  std::thread installer_holder([&]() {
    HANDLE mutex = ::CreateMutexW(nullptr, TRUE, names.mutex_name.c_str());
    EXPECT_TRUE(mutex != nullptr);
    lock_acquired.store(true);
    while (!release_lock.load()) {
      ::Sleep(5);
    }
    if (mutex != nullptr) {
      ::ReleaseMutex(mutex);
      ::CloseHandle(mutex);
    }
    holder_done.store(true);
  });

  while (!lock_acquired.load()) {
    ::Sleep(2);
  }

  // Relaunching old UI (A) while the installer holds the mutex must be blocked.
  {
    SingleInstanceGuard restart_a(names);
    const auto res = restart_a.AcquireOrNotify(false, 250);
    EXPECT_TRUE(res == SingleInstanceAcquireResult::kSecondaryTimedOut);
    EXPECT_TRUE(!restart_a.is_primary());
  }

  // Release the installer lock right before launching the new UI (B).
  release_lock.store(true);
  installer_holder.join();
  EXPECT_TRUE(holder_done.load());

  SingleInstanceGuard launch_b(names);
  const auto res_b = launch_b.AcquireOrNotify(false, 3000);
  EXPECT_TRUE(res_b == SingleInstanceAcquireResult::kPrimary);
  EXPECT_TRUE(launch_b.is_primary());
  launch_b.Release();
}

void TestUpgradeDirChangeHklmAToBWithWaitingOldUi() {
  const auto names = MakeTestNames(L"UpgradeAToBRace");
  const std::wstring dir_a = L"C:\\Program Files\\Gungnir VPN";
  const std::wstring dir_b = L"D:\\Custom\\Gungnir VPN";
  const std::wstring exe_a = dir_a + L"\\gungnir_vpn.exe";
  const std::wstring exe_b = dir_b + L"\\gungnir_vpn.exe";

  // In-memory HKLM registry model (no real registry reads/writes).
  std::wstring hklm_install_dir = dir_a;
  // Saved A captured in InitializeSetup/PrepareToInstall before HKLM overwrite.
  const std::wstring saved_previous_dir = hklm_install_dir;

  auto matches_target_paths = [](const std::wstring& exe_path,
                                 const std::vector<std::wstring>& targets) {
    for (const auto& candidate : targets) {
      if (!candidate.empty() && ::_wcsicmp(exe_path.c_str(), candidate.c_str()) == 0) {
        return true;
      }
    }
    return false;
  };

  std::atomic<bool> lock_acquired{false};
  std::atomic<bool> release_lock{false};
  std::thread installer_holder([&]() {
    HANDLE mutex = ::CreateMutexW(nullptr, TRUE, names.mutex_name.c_str());
    EXPECT_TRUE(mutex != nullptr);
    lock_acquired.store(true);
    while (!release_lock.load()) {
      ::Sleep(5);
    }
    if (mutex != nullptr) {
      ::ReleaseMutex(mutex);
      ::CloseHandle(mutex);
    }
  });

  while (!lock_acquired.load()) {
    ::Sleep(2);
  }

  // Old UI (A) starts during install and blocks waiting on the mutex (no window yet).
  std::atomic<bool> a_became_primary{false};
  std::atomic<bool> a_stop{false};
  std::atomic<int> a_exit_count{0};
  std::atomic<HWND> a_ctrl_hwnd{nullptr};
  std::thread waiting_a_thread([&]() {
    SingleInstanceGuard waiting_a(names);
    waiting_a.SetCallbacks(
        []() {},
        [&]() {
          a_exit_count.fetch_add(1);
          a_stop.store(true);
        });
    const auto res_a = waiting_a.AcquireOrNotify(false, 8000);
    EXPECT_TRUE(res_a == SingleInstanceAcquireResult::kPrimary);
    a_ctrl_hwnd.store(waiting_a.control_hwnd());
    a_became_primary.store(true);
    PumpMessagesUntil(a_stop, 8000);
    waiting_a.Release();
  });

  ::Sleep(120);
  EXPECT_TRUE(!a_became_primary.load());
  EXPECT_TRUE(::FindWindowExW(nullptr, nullptr,
                              names.control_window_class.c_str(),
                              names.control_window_title.c_str()) == nullptr);

  // Installer writes [Files] to B and overwrites HKLM from A to B in the model.
  hklm_install_dir = dir_b;
  EXPECT_TRUE(hklm_install_dir == dir_b);

  // Release the installer mutex; waiting old UI (A) wakes up and grabs ownership.
  release_lock.store(true);
  installer_holder.join();

  const ULONGLONG wait_start = ::GetTickCount64();
  while (!a_became_primary.load() && (::GetTickCount64() - wait_start) < 2000) {
    ::Sleep(5);
  }
  EXPECT_TRUE(a_became_primary.load());
  EXPECT_TRUE(a_ctrl_hwnd.load() != nullptr);

  // Without saved A, post-overwrite HKLM (B) fails to match waiting old UI (A).
  const std::vector<std::wstring> stale_targets = {
      exe_b, hklm_install_dir + L"\\gungnir_vpn.exe"};
  EXPECT_TRUE(!matches_target_paths(exe_a, stale_targets));

  // With saved A preserved before HKLM overwrite, StopRunningUI matches and closes A.
  const std::vector<std::wstring> preserved_targets = {
      exe_b, saved_previous_dir + L"\\gungnir_vpn.exe"};
  EXPECT_TRUE(matches_target_paths(exe_a, preserved_targets));

  const HWND ctrl = ::FindWindowExW(nullptr, nullptr,
                                    names.control_window_class.c_str(),
                                    names.control_window_title.c_str());
  EXPECT_TRUE(ctrl != nullptr && ctrl == a_ctrl_hwnd.load());
  const UINT exit_msg =
      ::RegisterWindowMessageW(names.exit_message_name.c_str());
  DWORD_PTR reply = 0;
  const LRESULT sent = ::SendMessageTimeoutW(
      ctrl, exit_msg, SingleInstanceGuard::kCmdExit, 0,
      SMTO_ABORTIFHUNG | SMTO_NORMAL, 2000, &reply);
  EXPECT_TRUE(sent != 0);
  EXPECT_TRUE(reply == SingleInstanceGuard::kReplyAccepted);

  waiting_a_thread.join();

  // Confirm the mutex is completely gone before launching B.
  HANDLE probe = ::OpenMutexW(SYNCHRONIZE, FALSE, names.mutex_name.c_str());
  EXPECT_TRUE(probe == nullptr && ::GetLastError() == ERROR_FILE_NOT_FOUND);
  if (probe != nullptr) {
    ::CloseHandle(probe);
  }

  SingleInstanceGuard launch_b(names);
  const auto res_b = launch_b.AcquireOrNotify(false, 3000);
  EXPECT_TRUE(res_b == SingleInstanceAcquireResult::kPrimary);
  EXPECT_TRUE(launch_b.is_primary());
  EXPECT_TRUE(a_exit_count.load() == 1);
  launch_b.Release();

  // Failure path: if waiting old UI (A) stays holding the mutex after release,
  // drain fails, B launch is blocked, and installer returns an error.
  const auto fail_names = MakeTestNames(L"UpgradeAToBFailClose");
  std::atomic<bool> fail_lock_acquired{false};
  std::atomic<bool> fail_release_lock{false};
  std::thread fail_holder([&]() {
    HANDLE mutex = ::CreateMutexW(nullptr, TRUE, fail_names.mutex_name.c_str());
    EXPECT_TRUE(mutex != nullptr);
    fail_lock_acquired.store(true);
    while (!fail_release_lock.load()) {
      ::Sleep(5);
    }
    if (mutex != nullptr) {
      ::ReleaseMutex(mutex);
      ::CloseHandle(mutex);
    }
  });
  while (!fail_lock_acquired.load()) {
    ::Sleep(2);
  }

  std::atomic<bool> stubborn_ready{false};
  std::atomic<bool> stubborn_stop{false};
  std::thread stubborn_a([&]() {
    SingleInstanceGuard guard_a(fail_names);
    guard_a.SetCallbacks([]() {}, []() {
      // Intentionally ignore exit to simulate failed close.
    });
    const auto res = guard_a.AcquireOrNotify(false, 8000);
    EXPECT_TRUE(res == SingleInstanceAcquireResult::kPrimary);
    stubborn_ready.store(true);
    PumpMessagesUntil(stubborn_stop, 5000);
    guard_a.Release();
  });

  ::Sleep(80);
  fail_release_lock.store(true);
  fail_holder.join();
  while (!stubborn_ready.load()) {
    ::Sleep(5);
  }

  bool drain_ok = false;
  for (int attempt = 0; attempt < 3; ++attempt) {
    ::Sleep(30);
    HANDLE fail_probe =
        ::OpenMutexW(SYNCHRONIZE, FALSE, fail_names.mutex_name.c_str());
    if (fail_probe == nullptr && ::GetLastError() == ERROR_FILE_NOT_FOUND) {
      drain_ok = true;
      break;
    }
    if (fail_probe != nullptr) {
      ::CloseHandle(fail_probe);
    }
  }
  EXPECT_TRUE(!drain_ok);
  const bool should_launch_b = drain_ok;
  const int setup_exit_code = drain_ok ? 0 : 1;
  EXPECT_TRUE(!should_launch_b);
  EXPECT_TRUE(setup_exit_code == 1);

  stubborn_stop.store(true);
  stubborn_a.join();
}

}  // namespace

int main(int argc, char** argv) {
  if (argc >= 3 && std::strcmp(argv[1], "--low-il-secondary") == 0) {
    const int len =
        ::MultiByteToWideChar(CP_UTF8, 0, argv[2], -1, nullptr, 0);
    std::wstring suffix(len > 0 ? len - 1 : 0, L'\0');
    if (len > 1) {
      ::MultiByteToWideChar(CP_UTF8, 0, argv[2], -1, &suffix[0], len);
    }
    return RunLowIntegritySecondaryChild(suffix);
  }

  TestDefaultNamesUseLocalSessionNamespace();
  TestPrimarySecondaryAndMinimizedSuppression();
  TestStartupRaceWaitsForReadyAndActivates();
  TestShutdownRaceHandoffBecomesNewPrimary();
  TestLowIntegritySecondaryActivatesPrimaryWithoutWeakeningProtection();
  TestAccessDeniedMutexAndEventSimulationActivatesPrimary();
  TestControlWindowIgnoresWmCloseAndStillActivates();
  TestExternalInstallerMutexBlocksRestartUntilReleased();
  TestUpgradeDirChangeHklmAToBWithWaitingOldUi();

  if (g_failures > 0) {
    std::fprintf(stderr, "FAILED: %d check(s)\n", g_failures);
    return 1;
  }
  std::printf("OK: all SingleInstanceGuard regression tests passed.\n");
  return 0;
}

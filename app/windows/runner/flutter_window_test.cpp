#include "flutter_window.h"
#include "single_instance.h"

#include <windows.h>

#include <atomic>
#include <cstdio>
#include <string>
#include <thread>

void RegisterPlugins(flutter::PluginRegistry*) {}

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
  names.mutex_name = L"Local\\GungnirVPN.FWTest.Mutex." + suffix;
  names.ready_event_name = L"Local\\GungnirVPN.FWTest.Ready." + suffix;
  names.control_window_class = L"GungnirVPN.FWTest.ControlWindow." + suffix;
  names.control_window_title = L"GungnirVPN.FWTest.ControlWindow." + suffix;
  names.activate_message_name = L"GungnirVPN.FWTest.Activate." + suffix;
  names.exit_message_name = L"GungnirVPN.FWTest.Exit." + suffix;
  return names;
}

void PumpPendingMessages() {
  MSG msg{};
  while (::PeekMessageW(&msg, nullptr, 0, 0, PM_REMOVE)) {
    ::TranslateMessage(&msg);
    ::DispatchMessageW(&msg);
  }
}

void TestPreWiredCallbackIgnoresDestroyWithoutHwndAndFiresOnceOnWmDestroy() {
  const auto names = MakeTestNames(L"PreWired");
  SingleInstanceGuard guard(names);
  EXPECT_TRUE(guard.AcquireOrNotify(true, 3000) ==
              SingleInstanceAcquireResult::kPrimary);

  flutter::DartProject project(L"data");
  FlutterWindow window(project, /*start_minimized=*/true);

  std::atomic<int> begin_shutdown_calls{0};
  window.SetOnBeginShutdown([&]() {
    begin_shutdown_calls.fetch_add(1);
    guard.BeginShutdown();
  });

  Win32Window::Point origin(10, 10);
  Win32Window::Size size(360, 640);
  EXPECT_TRUE(window.Create(L"Gungnir VPN Test", origin, size));
  EXPECT_TRUE(window.GetHandle() != nullptr);

  // Win32Window::Create() invokes Destroy() -> OnDestroy() before creating an
  // HWND; FlutterWindow::OnDestroy() must not trigger shutdown without a window.
  EXPECT_TRUE(begin_shutdown_calls.load() == 0);
  EXPECT_TRUE(!guard.is_shutting_down());

  // Verify the guard still accepts secondary launches on a background thread.
  std::atomic<bool> secondary_done{false};
  SingleInstanceAcquireResult secondary_res = SingleInstanceAcquireResult::kError;
  std::thread secondary_thread([&]() {
    SingleInstanceGuard secondary(names);
    secondary_res = secondary.AcquireOrNotify(true, 3000);
    secondary_done.store(true);
  });

  const ULONGLONG wait_start = ::GetTickCount64();
  while (!secondary_done.load() && (::GetTickCount64() - wait_start < 4000)) {
    PumpPendingMessages();
    ::Sleep(10);
  }
  secondary_thread.join();
  EXPECT_TRUE(secondary_res == SingleInstanceAcquireResult::kSecondaryHandled);
  EXPECT_TRUE(!guard.is_shutting_down());

  // Simulate WM_DESTROY directly (Win32Window clears window_handle_ before
  // calling Destroy() -> OnDestroy()). Shutdown callback must fire once.
  EXPECT_TRUE(::DestroyWindow(window.GetHandle()) != FALSE);
  PumpPendingMessages();
  EXPECT_TRUE(window.GetHandle() == nullptr);
  EXPECT_TRUE(begin_shutdown_calls.load() == 1);
  EXPECT_TRUE(guard.is_shutting_down());

  // Repeating Destroy() during teardown must not fire OnBeginShutdown again.
  window.Destroy();
  EXPECT_TRUE(begin_shutdown_calls.load() == 1);

  guard.Release();
}

void TestMainSequenceKeepsGuardLiveUntilExplicitShutdown() {
  const auto names = MakeTestNames(L"MainSequence");
  SingleInstanceGuard single_instance(names);
  EXPECT_TRUE(single_instance.AcquireOrNotify(false, 3000) ==
              SingleInstanceAcquireResult::kPrimary);

  flutter::DartProject project(L"data");
  FlutterWindow window(project, /*start_minimized=*/true);
  bool pending_activate_before_window = false;
  bool pending_exit_before_window = false;
  std::atomic<int> activate_callbacks{0};
  std::atomic<int> exit_callbacks{0};

  single_instance.SetCallbacks(
      [&]() {
        activate_callbacks.fetch_add(1);
        if (window.GetHandle() != nullptr) {
          window.RequestActivate();
        } else {
          pending_activate_before_window = true;
        }
      },
      [&]() {
        exit_callbacks.fetch_add(1);
        if (window.GetHandle() != nullptr) {
          window.RequestShutdown();
        } else {
          pending_exit_before_window = true;
        }
      });

  Win32Window::Point origin(10, 10);
  Win32Window::Size size(360, 640);
  EXPECT_TRUE(window.Create(L"Gungnir VPN Test Main", origin, size));
  window.SetOnBeginShutdown([&]() { single_instance.BeginShutdown(); });
  window.SetQuitOnClose(true);
  EXPECT_TRUE(!pending_exit_before_window);
  EXPECT_TRUE(!pending_activate_before_window);
  EXPECT_TRUE(!single_instance.is_shutting_down());

  // Relaunch from a secondary process must activate the running FlutterWindow.
  std::atomic<bool> secondary_done{false};
  SingleInstanceAcquireResult secondary_res = SingleInstanceAcquireResult::kError;
  std::thread secondary_thread([&]() {
    SingleInstanceGuard secondary(names);
    secondary_res = secondary.AcquireOrNotify(false, 3000);
    secondary_done.store(true);
  });

  const ULONGLONG act_start = ::GetTickCount64();
  while (!secondary_done.load() && (::GetTickCount64() - act_start < 4000)) {
    PumpPendingMessages();
    ::Sleep(10);
  }
  secondary_thread.join();
  EXPECT_TRUE(secondary_res == SingleInstanceAcquireResult::kSecondaryHandled);
  EXPECT_TRUE(activate_callbacks.load() == 1);
  EXPECT_TRUE(!single_instance.is_shutting_down());

  // Installer exit message triggers RequestShutdown -> BeginShutdown + Destroy.
  std::atomic<bool> exit_sent_done{false};
  LRESULT exit_sent = 0;
  DWORD_PTR exit_reply = 0;
  std::thread exit_thread([&]() {
    exit_sent = ::SendMessageTimeoutW(
        single_instance.control_hwnd(), single_instance.exit_message(),
        SingleInstanceGuard::kCmdExit, 0, SMTO_ABORTIFHUNG | SMTO_NORMAL, 2000,
        &exit_reply);
    exit_sent_done.store(true);
  });

  const ULONGLONG exit_start = ::GetTickCount64();
  while (!exit_sent_done.load() && (::GetTickCount64() - exit_start < 4000)) {
    PumpPendingMessages();
    ::Sleep(10);
  }
  exit_thread.join();
  PumpPendingMessages();

  EXPECT_TRUE(exit_sent != 0);
  EXPECT_TRUE(exit_reply == SingleInstanceGuard::kReplyAccepted);
  EXPECT_TRUE(exit_callbacks.load() == 1);
  EXPECT_TRUE(single_instance.is_shutting_down());
  EXPECT_TRUE(window.GetHandle() == nullptr);

  window.Destroy();
  single_instance.Release();
}

}  // namespace

int main() {
  ::CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED);
  TestPreWiredCallbackIgnoresDestroyWithoutHwndAndFiresOnceOnWmDestroy();
  TestMainSequenceKeepsGuardLiveUntilExplicitShutdown();
  ::CoUninitialize();

  if (g_failures > 0) {
    std::fprintf(stderr, "FAILED: %d check(s)\n", g_failures);
    return 1;
  }
  std::printf("OK: all FlutterWindow lifecycle & SingleInstanceGuard tests passed.\n");
  return 0;
}

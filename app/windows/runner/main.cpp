#include <flutter/dart_project.h>
#include <flutter/flutter_view_controller.h>
#include <windows.h>

#include <algorithm>

#include "flutter_window.h"
#include "single_instance.h"
#include "utils.h"

int APIENTRY wWinMain(_In_ HINSTANCE instance, _In_opt_ HINSTANCE prev,
                      _In_ wchar_t *command_line, _In_ int show_command) {
  std::vector<std::string> command_line_arguments =
      GetCommandLineArguments();
  const bool start_minimized =
      std::find(command_line_arguments.begin(), command_line_arguments.end(),
                "--minimized") != command_line_arguments.end();

  // Enforce a single UI instance per Windows session before creating any GUI
  // windows or attaching a debug console.
  SingleInstanceGuard single_instance;
  const SingleInstanceAcquireResult acquire_result =
      single_instance.AcquireOrNotify(start_minimized);
  if (acquire_result == SingleInstanceAcquireResult::kSecondaryHandled ||
      acquire_result == SingleInstanceAcquireResult::kSecondaryTimedOut) {
    return EXIT_SUCCESS;
  }
  if (acquire_result == SingleInstanceAcquireResult::kError) {
    return EXIT_FAILURE;
  }

  // Attach to console when present (e.g., 'flutter run') or create a
  // new console when running with a debugger.
  if (!::AttachConsole(ATTACH_PARENT_PROCESS) && ::IsDebuggerPresent()) {
    CreateAndAttachConsole();
  }

  // Initialize COM, so that it is available for use in the library and/or
  // plugins.
  ::CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED);

  flutter::DartProject project(L"data");
  project.set_dart_entrypoint_arguments(std::move(command_line_arguments));

  FlutterWindow window(project, start_minimized);
  bool pending_activate_before_window = false;
  bool pending_exit_before_window = false;
  single_instance.SetCallbacks(
      [&]() {
        if (window.GetHandle() != nullptr) {
          window.RequestActivate();
        } else {
          pending_activate_before_window = true;
        }
      },
      [&]() {
        if (window.GetHandle() != nullptr) {
          window.RequestShutdown();
        } else {
          pending_exit_before_window = true;
        }
      });

  Win32Window::Point origin(10, 10);
  Win32Window::Size size(420, 760);
  if (!window.Create(L"Gungnir VPN", origin, size)) {
    single_instance.Release();
    ::CoUninitialize();
    return EXIT_FAILURE;
  }
  window.SetOnBeginShutdown([&]() { single_instance.BeginShutdown(); });
  window.SetQuitOnClose(true);

  if (pending_exit_before_window) {
    window.RequestShutdown();
  } else if (pending_activate_before_window) {
    window.RequestActivate();
  }

  ::MSG msg;
  while (::GetMessage(&msg, nullptr, 0, 0)) {
    ::TranslateMessage(&msg);
    ::DispatchMessage(&msg);
  }

  window.Destroy();
  single_instance.Release();
  ::CoUninitialize();
  return EXIT_SUCCESS;
}

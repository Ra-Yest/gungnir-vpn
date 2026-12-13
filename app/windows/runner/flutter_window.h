#ifndef RUNNER_FLUTTER_WINDOW_H_
#define RUNNER_FLUTTER_WINDOW_H_

#include <flutter/dart_project.h>
#include <flutter/encodable_value.h>
#include <flutter/flutter_view_controller.h>
#include <flutter/method_channel.h>

#include <functional>
#include <memory>

#include "win32_window.h"

// A window that hosts the Flutter view and bridges single-instance / lifecycle
// control events with the Dart desktop shell.
class FlutterWindow : public Win32Window {
 public:
  // Creates a new FlutterWindow hosting a Flutter view running |project|.
  explicit FlutterWindow(const flutter::DartProject& project,
                         bool start_minimized = false);
  virtual ~FlutterWindow();

  // Registers a callback invoked when the UI begins shutting down.
  void SetOnBeginShutdown(std::function<void()> on_begin_shutdown);

  // Restores and activates the main application window (or queues activation
  // until the Dart desktop shell finishes initializing).
  void RequestActivate();

  // Requests clean UI shutdown (bypassing minimize-to-tray) with a fallback
  // Win32 termination timer if the Dart isolate does not exit in time.
  void RequestShutdown();

 protected:
  // Win32Window:
  bool OnCreate() override;
  void OnDestroy() override;
  LRESULT MessageHandler(HWND window, UINT const message, WPARAM const wparam,
                         LPARAM const lparam) noexcept override;

 private:
  static constexpr UINT_PTR kShutdownFallbackTimerId = 1001;
  static constexpr UINT kShutdownFallbackTimeoutMs = 3500;

  void HandleLifecycleMethodCall(
      const flutter::MethodCall<flutter::EncodableValue>& call,
      std::unique_ptr<flutter::MethodResult<flutter::EncodableValue>> result);

  // The project to run.
  flutter::DartProject project_;
  bool start_minimized_ = false;

  // The Flutter instance hosted by this window.
  std::unique_ptr<flutter::FlutterViewController> flutter_controller_;
  std::unique_ptr<flutter::MethodChannel<flutter::EncodableValue>>
      lifecycle_channel_;

  bool dart_ready_ = false;
  bool pending_activate_ = false;
  bool pending_shutdown_ = false;
  bool shutdown_requested_ = false;
  bool window_created_ = false;
  std::function<void()> on_begin_shutdown_;
};

#endif  // RUNNER_FLUTTER_WINDOW_H_

#include "flutter_window.h"

#include <flutter/standard_method_codec.h>

#include <optional>
#include <utility>

#include "flutter/generated_plugin_registrant.h"

namespace {

constexpr char kAppLifecycleChannelName[] = "gungnir/app_lifecycle";

}  // namespace

FlutterWindow::FlutterWindow(const flutter::DartProject& project,
                             bool start_minimized)
    : project_(project), start_minimized_(start_minimized) {}

FlutterWindow::~FlutterWindow() {}

void FlutterWindow::SetOnBeginShutdown(
    std::function<void()> on_begin_shutdown) {
  on_begin_shutdown_ = std::move(on_begin_shutdown);
}

void FlutterWindow::RequestActivate() {
  if (shutdown_requested_) {
    return;
  }
  if (dart_ready_ && lifecycle_channel_) {
    lifecycle_channel_->InvokeMethod("activateMainWindow", nullptr);
    return;
  }
  pending_activate_ = true;
}

void FlutterWindow::RequestShutdown() {
  if (shutdown_requested_) {
    return;
  }
  shutdown_requested_ = true;
  if (on_begin_shutdown_) {
    on_begin_shutdown_();
  }

  if (HWND hwnd = GetHandle()) {
    ::SetTimer(hwnd, kShutdownFallbackTimerId, kShutdownFallbackTimeoutMs,
               nullptr);
  }

  if (dart_ready_ && lifecycle_channel_) {
    lifecycle_channel_->InvokeMethod("requestShutdown", nullptr);
    return;
  }

  pending_shutdown_ = true;
  // Dart shell is not ready yet (no tray/window state to flush); exit promptly.
  Destroy();
  ::PostQuitMessage(0);
}

void FlutterWindow::HandleLifecycleMethodCall(
    const flutter::MethodCall<flutter::EncodableValue>& call,
    std::unique_ptr<flutter::MethodResult<flutter::EncodableValue>> result) {
  if (call.method_name() == "markReady") {
    dart_ready_ = true;
    const bool should_activate = pending_activate_ && !shutdown_requested_;
    const bool should_shutdown = pending_shutdown_ || shutdown_requested_;
    pending_activate_ = false;
    pending_shutdown_ = false;

    flutter::EncodableMap payload;
    payload[flutter::EncodableValue("pendingActivate")] =
        flutter::EncodableValue(should_activate);
    payload[flutter::EncodableValue("pendingShutdown")] =
        flutter::EncodableValue(should_shutdown);
    result->Success(flutter::EncodableValue(payload));
    return;
  }

  if (call.method_name() == "beginShutdown") {
    shutdown_requested_ = true;
    if (on_begin_shutdown_) {
      on_begin_shutdown_();
    }
    result->Success(flutter::EncodableValue(true));
    return;
  }

  result->NotImplemented();
}

bool FlutterWindow::OnCreate() {
  if (!Win32Window::OnCreate()) {
    return false;
  }
  window_created_ = true;

  RECT frame = GetClientArea();

  // The size here must match the window dimensions to avoid unnecessary surface
  // creation / destruction in the startup path.
  flutter_controller_ = std::make_unique<flutter::FlutterViewController>(
      frame.right - frame.left, frame.bottom - frame.top, project_);
  // Ensure that basic setup of the controller was successful.
  if (!flutter_controller_->engine() || !flutter_controller_->view()) {
    return false;
  }
  RegisterPlugins(flutter_controller_->engine());
  SetChildContent(flutter_controller_->view()->GetNativeWindow());

  lifecycle_channel_ =
      std::make_unique<flutter::MethodChannel<flutter::EncodableValue>>(
          flutter_controller_->engine()->messenger(), kAppLifecycleChannelName,
          &flutter::StandardMethodCodec::GetInstance());
  lifecycle_channel_->SetMethodCallHandler(
      [this](const auto& call, auto result) {
        HandleLifecycleMethodCall(call, std::move(result));
      });

  flutter_controller_->engine()->SetNextFrameCallback([&]() {
    if (!start_minimized_ || pending_activate_) {
      this->Show();
    }
  });

  // Flutter can complete the first frame before the "show window" callback is
  // registered. The following call ensures a frame is pending to ensure the
  // window is shown. It is a no-op if the first frame hasn't completed yet.
  flutter_controller_->ForceRedraw();

  return true;
}

void FlutterWindow::OnDestroy() {
  if (HWND hwnd = GetHandle()) {
    ::KillTimer(hwnd, kShutdownFallbackTimerId);
  }
  const bool had_window = window_created_ || GetHandle() != nullptr ||
                          lifecycle_channel_ != nullptr ||
                          flutter_controller_ != nullptr;
  window_created_ = false;
  if (had_window && on_begin_shutdown_) {
    on_begin_shutdown_();
  }
  if (lifecycle_channel_) {
    lifecycle_channel_->SetMethodCallHandler(nullptr);
    lifecycle_channel_ = nullptr;
  }
  if (flutter_controller_) {
    flutter_controller_ = nullptr;
  }

  Win32Window::OnDestroy();
}

LRESULT
FlutterWindow::MessageHandler(HWND hwnd, UINT const message,
                              WPARAM const wparam,
                              LPARAM const lparam) noexcept {
  static const UINT taskbar_created = RegisterWindowMessageW(L"TaskbarCreated");
  if (taskbar_created != 0 && message == taskbar_created && dart_ready_ &&
      !shutdown_requested_ && lifecycle_channel_) {
    lifecycle_channel_->InvokeMethod("taskbarCreated", nullptr);
  }

  // Give Flutter, including plugins, an opportunity to handle window messages.
  if (flutter_controller_) {
    std::optional<LRESULT> result =
        flutter_controller_->HandleTopLevelWindowProc(hwnd, message, wparam,
                                                      lparam);
    if (result) {
      return *result;
    }
  }

  switch (message) {
    case WM_FONTCHANGE:
      if (flutter_controller_ && flutter_controller_->engine()) {
        flutter_controller_->engine()->ReloadSystemFonts();
      }
      break;
    case WM_TIMER:
      if (wparam == kShutdownFallbackTimerId) {
        ::KillTimer(hwnd, kShutdownFallbackTimerId);
        Destroy();
        ::PostQuitMessage(0);
        return 0;
      }
      break;
  }

  return Win32Window::MessageHandler(hwnd, message, wparam, lparam);
}

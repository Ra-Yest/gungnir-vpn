#ifndef RUNNER_SINGLE_INSTANCE_H_
#define RUNNER_SINGLE_INSTANCE_H_

#include <windows.h>

#include <functional>
#include <string>

// Result of attempting to acquire the per-session single-instance lock.
enum class SingleInstanceAcquireResult {
  // This process acquired the session mutex and owns the primary instance.
  kPrimary,
  // Another instance was already running and handled the relaunch (or was
  // pinged when --minimized was passed).
  kSecondaryHandled,
  // Another instance owns the session lock, but did not acknowledge within
  // the timeout; a fallback activation post was attempted if needed.
  kSecondaryTimedOut,
  // Creating or waiting on the session synchronization primitives failed.
  kError,
};

// Coordinates per-session single-instance enforcement, startup/shutdown race
// protection, window restoration from tray, and privileged installer shutdown.
class SingleInstanceGuard {
 public:
  struct Names {
    std::wstring mutex_name = L"Local\\GungnirVPN.UI.SingleInstance.Mutex";
    std::wstring ready_event_name = L"Local\\GungnirVPN.UI.SingleInstance.Ready";
    std::wstring control_window_class = L"GungnirVPN.Runner.ControlWindow";
    std::wstring control_window_title = L"GungnirVPN.Runner.ControlWindow";
    std::wstring activate_message_name = L"GungnirVPN.Runner.Activate.v1";
    std::wstring exit_message_name = L"GungnirVPN.Runner.Exit.v1";
  };

  static constexpr WPARAM kCmdActivate = 1;
  static constexpr WPARAM kCmdExit = 2;
  static constexpr WPARAM kCmdPing = 3;

  static constexpr LRESULT kReplyIgnored = 0;
  static constexpr LRESULT kReplyAccepted = 1;
  static constexpr LRESULT kReplyShuttingDown = 2;

  SingleInstanceGuard();
  explicit SingleInstanceGuard(Names names);
  ~SingleInstanceGuard();

  SingleInstanceGuard(const SingleInstanceGuard&) = delete;
  SingleInstanceGuard& operator=(const SingleInstanceGuard&) = delete;

  // Acquires the per-session mutex or notifies the active instance to restore
  // its main window (unless |suppress_activate| is true).
  SingleInstanceAcquireResult AcquireOrNotify(bool suppress_activate,
                                              DWORD timeout_ms = 8000);

  // Registers callbacks invoked on the primary UI thread when a secondary
  // instance requests window restoration or the installer requests exit.
  void SetCallbacks(std::function<void()> on_activate,
                    std::function<void()> on_exit);

  // Marks the primary instance as shutting down so racing launches wait on the
  // mutex rather than activating a terminating process.
  void BeginShutdown();

  // Destroys the control window and releases kernel synchronization objects.
  void Release();

  HWND control_hwnd() const { return control_hwnd_; }
  UINT activate_message() const { return activate_message_; }
  UINT exit_message() const { return exit_message_; }
  bool is_primary() const { return owns_mutex_; }
  bool is_shutting_down() const { return shutting_down_; }

 private:
  static LRESULT CALLBACK ControlWndProc(HWND hwnd,
                                         UINT message,
                                         WPARAM wparam,
                                         LPARAM lparam) noexcept;

  bool CreateControlWindow();
  void DestroyControlWindow();
  HWND FindControlWindow() const;
  bool BecomePrimary();
  LRESULT HandleControlMessage(HWND hwnd,
                               UINT message,
                               WPARAM wparam,
                               LPARAM lparam) noexcept;

  Names names_;
  HANDLE mutex_ = nullptr;
  HANDLE ready_event_ = nullptr;
  HWND control_hwnd_ = nullptr;
  ATOM control_class_atom_ = 0;
  UINT activate_message_ = 0;
  UINT exit_message_ = 0;
  bool owns_mutex_ = false;
  bool shutting_down_ = false;
  std::function<void()> on_activate_;
  std::function<void()> on_exit_;
};

#endif  // RUNNER_SINGLE_INSTANCE_H_

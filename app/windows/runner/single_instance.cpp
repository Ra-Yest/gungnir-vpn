#include "single_instance.h"

#include <sddl.h>

#include <algorithm>
#include <utility>
#include <vector>

namespace {

bool QueryCurrentProcessSecurityInfo(std::wstring* user_sid_out,
                                     bool* is_elevated_out) {
  if (user_sid_out == nullptr || is_elevated_out == nullptr) {
    return false;
  }
  user_sid_out->clear();
  *is_elevated_out = false;

  HANDLE token = nullptr;
  if (!::OpenProcessToken(::GetCurrentProcess(), TOKEN_QUERY, &token)) {
    return false;
  }

  DWORD user_len = 0;
  ::GetTokenInformation(token, TokenUser, nullptr, 0, &user_len);
  if (user_len == 0) {
    ::CloseHandle(token);
    return false;
  }
  std::vector<BYTE> user_buf(user_len);
  if (!::GetTokenInformation(token, TokenUser, user_buf.data(), user_len,
                             &user_len)) {
    ::CloseHandle(token);
    return false;
  }
  LPWSTR sid_str = nullptr;
  const auto* token_user = reinterpret_cast<const TOKEN_USER*>(user_buf.data());
  if (!::ConvertSidToStringSidW(token_user->User.Sid, &sid_str)) {
    ::CloseHandle(token);
    return false;
  }
  *user_sid_out = sid_str;
  ::LocalFree(sid_str);

  DWORD il_len = 0;
  ::GetTokenInformation(token, TokenIntegrityLevel, nullptr, 0, &il_len);
  if (il_len > 0) {
    std::vector<BYTE> il_buf(il_len);
    if (::GetTokenInformation(token, TokenIntegrityLevel, il_buf.data(), il_len,
                              &il_len)) {
      const auto* tml =
          reinterpret_cast<const TOKEN_MANDATORY_LABEL*>(il_buf.data());
      const PUCHAR count_ptr = ::GetSidSubAuthorityCount(tml->Label.Sid);
      if (count_ptr != nullptr && *count_ptr > 0) {
        const DWORD rid =
            *::GetSidSubAuthority(tml->Label.Sid, static_cast<DWORD>(*count_ptr - 1));
        *is_elevated_out = (rid >= SECURITY_MANDATORY_HIGH_RID);
      }
    }
  }

  ::CloseHandle(token);
  return !user_sid_out->empty();
}

class ScopedSyncSecurityAttributes {
 public:
  explicit ScopedSyncSecurityAttributes(bool synchronize_only_for_user) {
    std::wstring user_sid;
    bool is_elevated = false;
    if (!QueryCurrentProcessSecurityInfo(&user_sid, &is_elevated)) {
      return;
    }

    // Restrict kernel synchronization objects to SYSTEM, Administrators, and
    // the current user SID. For the mutex, or whenever running elevated, grant
    // the user SID only SYNCHRONIZE (0x00100000) so another process can wait on
    // handoff without gaining modify/delete/DACL rights; Windows MIC also
    // blocks write-up operations from lower integrity levels.
    const wchar_t* user_rights =
        (synchronize_only_for_user || is_elevated) ? L"0x00100000" : L"GA";
    const std::wstring sddl =
        L"D:(A;;GA;;;SY)(A;;GA;;;BA)(A;;" + std::wstring(user_rights) +
        L";;;" + user_sid + L")";
    if (!::ConvertStringSecurityDescriptorToSecurityDescriptorW(
            sddl.c_str(), SDDL_REVISION_1, &sd_, nullptr)) {
      sd_ = nullptr;
      return;
    }

    sa_.nLength = sizeof(SECURITY_ATTRIBUTES);
    sa_.lpSecurityDescriptor = sd_;
    sa_.bInheritHandle = FALSE;
    valid_ = true;
  }

  ~ScopedSyncSecurityAttributes() {
    if (sd_ != nullptr) {
      ::LocalFree(sd_);
      sd_ = nullptr;
    }
  }

  ScopedSyncSecurityAttributes(const ScopedSyncSecurityAttributes&) = delete;
  ScopedSyncSecurityAttributes& operator=(const ScopedSyncSecurityAttributes&) =
      delete;

  SECURITY_ATTRIBUTES* get() { return valid_ ? &sa_ : nullptr; }

 private:
  PSECURITY_DESCRIPTOR sd_ = nullptr;
  SECURITY_ATTRIBUTES sa_{};
  bool valid_ = false;
};

enum class WindowNotifyOutcome {
  kAccepted,
  kShuttingDownOrClosed,
  kRetry,
};

WindowNotifyOutcome TryNotifyControlWindow(HWND target,
                                           UINT activate_message,
                                           bool suppress_activate,
                                           DWORD remaining_ms) {
  if (target == nullptr) {
    return WindowNotifyOutcome::kRetry;
  }
  if (!suppress_activate) {
    DWORD owner_pid = 0;
    ::GetWindowThreadProcessId(target, &owner_pid);
    if (owner_pid != 0) {
      ::AllowSetForegroundWindow(owner_pid);
    }
  }

  const WPARAM cmd = suppress_activate ? SingleInstanceGuard::kCmdPing
                                       : SingleInstanceGuard::kCmdActivate;
  const DWORD cap = suppress_activate ? 1000 : 2000;
  const DWORD msg_timeout = std::min<DWORD>(remaining_ms, cap);
  DWORD_PTR reply = SingleInstanceGuard::kReplyIgnored;
  const LRESULT sent = ::SendMessageTimeoutW(
      target, activate_message, cmd, 0,
      SMTO_ABORTIFHUNG | SMTO_NORMAL, msg_timeout, &reply);
  if (sent != 0 && reply == SingleInstanceGuard::kReplyAccepted) {
    return WindowNotifyOutcome::kAccepted;
  }
  if ((sent != 0 && reply == SingleInstanceGuard::kReplyShuttingDown) ||
      !::IsWindow(target)) {
    return WindowNotifyOutcome::kShuttingDownOrClosed;
  }
  return WindowNotifyOutcome::kRetry;
}

DWORD RemainingTimeout(ULONGLONG start_tick, DWORD timeout_ms) {
  const ULONGLONG elapsed = ::GetTickCount64() - start_tick;
  if (elapsed >= timeout_ms) {
    return 0;
  }
  return static_cast<DWORD>(timeout_ms - elapsed);
}

void AllowActivateMessageFromLowerIntegrity(HWND hwnd, UINT message) {
  if (hwnd == nullptr || message == 0) {
    return;
  }
  // Allow a standard-user launch in the same session to restore the window
  // even if the active instance was started from an elevated context.
  // Never exempt exit_message_ here: only same/higher IL may request exit.
  ::ChangeWindowMessageFilterEx(hwnd, message, MSGFLT_ALLOW, nullptr);
}

}  // namespace

SingleInstanceGuard::SingleInstanceGuard() = default;

SingleInstanceGuard::SingleInstanceGuard(Names names)
    : names_(std::move(names)) {}

SingleInstanceGuard::~SingleInstanceGuard() {
  Release();
}

SingleInstanceAcquireResult SingleInstanceGuard::AcquireOrNotify(
    bool suppress_activate,
    DWORD timeout_ms) {
  Release();

  activate_message_ =
      ::RegisterWindowMessageW(names_.activate_message_name.c_str());
  exit_message_ = ::RegisterWindowMessageW(names_.exit_message_name.c_str());
  if (activate_message_ == 0 || exit_message_ == 0) {
    return SingleInstanceAcquireResult::kError;
  }

  ScopedSyncSecurityAttributes mutex_sa(/*synchronize_only_for_user=*/true);
  ScopedSyncSecurityAttributes event_sa(/*synchronize_only_for_user=*/false);
  bool mutex_already_exists = false;
  bool mutex_access_denied = false;
  for (int attempt = 0; attempt < 2; ++attempt) {
    mutex_ = ::CreateMutexW(mutex_sa.get(), TRUE, names_.mutex_name.c_str());
    if (mutex_ != nullptr) {
      mutex_already_exists = (::GetLastError() == ERROR_ALREADY_EXISTS);
      break;
    }

    const DWORD create_err = ::GetLastError();
    if (create_err != ERROR_ACCESS_DENIED) {
      return SingleInstanceAcquireResult::kError;
    }

    // Another instance (e.g., elevated UI) owns the mutex. Request only the
    // minimal right (SYNCHRONIZE) needed to observe handoff.
    mutex_ = ::OpenMutexW(SYNCHRONIZE, FALSE, names_.mutex_name.c_str());
    if (mutex_ != nullptr) {
      mutex_already_exists = true;
      break;
    }

    const DWORD open_err = ::GetLastError();
    if (open_err == ERROR_FILE_NOT_FOUND) {
      // Primary exited right between CreateMutexW and OpenMutexW; retry once.
      continue;
    }
    if (open_err == ERROR_ACCESS_DENIED) {
      // Even SYNCHRONIZE was denied (e.g., legacy default elevated ACL or
      // different admin user). Fall back to read-only control-window ping/activate.
      mutex_access_denied = true;
      break;
    }
    return SingleInstanceAcquireResult::kError;
  }

  if (mutex_ == nullptr && !mutex_access_denied) {
    return SingleInstanceAcquireResult::kError;
  }

  auto acquire_as_primary = [&]() -> SingleInstanceAcquireResult {
    owns_mutex_ = true;
    if (!BecomePrimary()) {
      Release();
      return SingleInstanceAcquireResult::kError;
    }
    return SingleInstanceAcquireResult::kPrimary;
  };

  auto try_claim_mutex = [&](DWORD wait_ms,
                             SingleInstanceAcquireResult* out_result) -> bool {
    if (mutex_ == nullptr) {
      return false;
    }
    const DWORD mutex_rc = ::WaitForSingleObject(mutex_, wait_ms);
    if (mutex_rc == WAIT_OBJECT_0 || mutex_rc == WAIT_ABANDONED) {
      *out_result = acquire_as_primary();
      return true;
    }
    return false;
  };

  if (mutex_ != nullptr && !mutex_already_exists) {
    return acquire_as_primary();
  }

  bool ready_event_access_denied = false;
  if (!mutex_access_denied) {
    // Another process created the mutex first. Open the ready event with
    // minimal rights (SYNCHRONIZE) so we wake up as soon as its control window
    // exists (or if it exits/crashes).
    ready_event_ =
        ::OpenEventW(SYNCHRONIZE, FALSE, names_.ready_event_name.c_str());
    if (ready_event_ == nullptr &&
        ::GetLastError() == ERROR_FILE_NOT_FOUND) {
      ready_event_ = ::CreateEventW(event_sa.get(), TRUE, FALSE,
                                    names_.ready_event_name.c_str());
      if (ready_event_ == nullptr &&
          ::GetLastError() == ERROR_ACCESS_DENIED) {
        ready_event_ = ::OpenEventW(SYNCHRONIZE, FALSE,
                                    names_.ready_event_name.c_str());
      }
    }
    if (ready_event_ == nullptr) {
      if (::GetLastError() == ERROR_ACCESS_DENIED) {
        ready_event_access_denied = true;
      } else {
        Release();
        return SingleInstanceAcquireResult::kError;
      }
    }
  }

  const ULONGLONG start_tick = ::GetTickCount64();
  SingleInstanceAcquireResult claimed_result = SingleInstanceAcquireResult::kError;
  if (mutex_access_denied || ready_event_access_denied) {
    while (true) {
      const DWORD remaining = RemainingTimeout(start_tick, timeout_ms);
      if (remaining == 0) {
        break;
      }

      if (try_claim_mutex(0, &claimed_result)) {
        return claimed_result;
      }

      const HWND target = FindControlWindow();
      const WindowNotifyOutcome outcome = TryNotifyControlWindow(
          target, activate_message_, suppress_activate, remaining);
      if (outcome == WindowNotifyOutcome::kAccepted) {
        Release();
        return SingleInstanceAcquireResult::kSecondaryHandled;
      }
      if (outcome == WindowNotifyOutcome::kShuttingDownOrClosed &&
          mutex_ == nullptr) {
        ::Sleep(std::min<DWORD>(remaining, 50));
        mutex_ = ::CreateMutexW(mutex_sa.get(), TRUE, names_.mutex_name.c_str());
        if (mutex_ != nullptr && ::GetLastError() != ERROR_ALREADY_EXISTS) {
          return acquire_as_primary();
        }
        continue;
      }

      if (mutex_ != nullptr) {
        if (try_claim_mutex(std::min<DWORD>(remaining, 50), &claimed_result)) {
          return claimed_result;
        }
      } else {
        ::Sleep(std::min<DWORD>(remaining, 50));
      }
    }
  } else {
    while (true) {
      const DWORD remaining = RemainingTimeout(start_tick, timeout_ms);
      if (remaining == 0) {
        break;
      }

      HANDLE wait_handles[2] = {ready_event_, mutex_};
      const DWORD wait_rc =
          ::WaitForMultipleObjects(2, wait_handles, FALSE, remaining);

      if (wait_rc == WAIT_OBJECT_0 + 1 || wait_rc == WAIT_ABANDONED_0 + 1) {
        // Previous primary exited or crashed; we now own the session mutex.
        return acquire_as_primary();
      }

      if (wait_rc == WAIT_TIMEOUT) {
        break;
      }

      if (wait_rc != WAIT_OBJECT_0) {
        Release();
        return SingleInstanceAcquireResult::kError;
      }

      // ready_event_ is signaled: locate the primary instance's control window.
      const HWND target = FindControlWindow();
      if (target == nullptr) {
        // Primary may be finishing shutdown and about to release mutex_.
        if (try_claim_mutex(std::min<DWORD>(remaining, 50), &claimed_result)) {
          return claimed_result;
        }
        continue;
      }

      const WindowNotifyOutcome outcome = TryNotifyControlWindow(
          target, activate_message_, suppress_activate, remaining);
      if (outcome == WindowNotifyOutcome::kAccepted) {
        Release();
        return SingleInstanceAcquireResult::kSecondaryHandled;
      }
      if (outcome == WindowNotifyOutcome::kShuttingDownOrClosed) {
        // Primary is shutting down; wait for mutex ownership and retry.
        if (try_claim_mutex(std::min<DWORD>(remaining, 100), &claimed_result)) {
          return claimed_result;
        }
        continue;
      }

      ::Sleep(std::min<DWORD>(remaining, 50));
    }
  }

  // Last-resort fallback if a live primary existed but was slow to pump messages.
  if (!suppress_activate) {
    if (const HWND target = FindControlWindow()) {
      DWORD owner_pid = 0;
      ::GetWindowThreadProcessId(target, &owner_pid);
      if (owner_pid != 0) {
        ::AllowSetForegroundWindow(owner_pid);
      }
      ::PostMessageW(target, activate_message_, kCmdActivate, 0);
    }
  }
  Release();
  return SingleInstanceAcquireResult::kSecondaryTimedOut;
}

void SingleInstanceGuard::SetCallbacks(std::function<void()> on_activate,
                                       std::function<void()> on_exit) {
  on_activate_ = std::move(on_activate);
  on_exit_ = std::move(on_exit);
}

void SingleInstanceGuard::BeginShutdown() {
  shutting_down_ = true;
  if (owns_mutex_ && ready_event_ != nullptr) {
    ::ResetEvent(ready_event_);
  }
}

void SingleInstanceGuard::Release() {
  if (owns_mutex_) {
    BeginShutdown();
    DestroyControlWindow();
  }

  if (ready_event_ != nullptr) {
    ::CloseHandle(ready_event_);
    ready_event_ = nullptr;
  }
  if (mutex_ != nullptr) {
    if (owns_mutex_) {
      ::ReleaseMutex(mutex_);
      owns_mutex_ = false;
    }
    ::CloseHandle(mutex_);
    mutex_ = nullptr;
  }
  shutting_down_ = false;
}

bool SingleInstanceGuard::BecomePrimary() {
  shutting_down_ = false;
  if (ready_event_ != nullptr) {
    // Drop any SYNCHRONIZE-only secondary handle before creating/opening the
    // event with EVENT_MODIFY_STATE as the new primary.
    ::CloseHandle(ready_event_);
    ready_event_ = nullptr;
  }
  ScopedSyncSecurityAttributes event_sa(/*synchronize_only_for_user=*/false);
  for (int attempt = 0; attempt < 10; ++attempt) {
    ready_event_ = ::CreateEventW(event_sa.get(), TRUE, FALSE,
                                  names_.ready_event_name.c_str());
    if (ready_event_ != nullptr) {
      break;
    }
    if (::GetLastError() != ERROR_ACCESS_DENIED) {
      return false;
    }
    ::Sleep(20);
  }
  if (ready_event_ == nullptr) {
    return false;
  }
  if (!::ResetEvent(ready_event_)) {
    return false;
  }
  if (!CreateControlWindow()) {
    return false;
  }
  if (!::SetEvent(ready_event_)) {
    return false;
  }
  return true;
}

bool SingleInstanceGuard::CreateControlWindow() {
  if (control_hwnd_ != nullptr) {
    return true;
  }

  HINSTANCE instance = ::GetModuleHandleW(nullptr);
  WNDCLASSEXW wc{};
  wc.cbSize = sizeof(WNDCLASSEXW);
  wc.lpfnWndProc = SingleInstanceGuard::ControlWndProc;
  wc.hInstance = instance;
  wc.lpszClassName = names_.control_window_class.c_str();

  control_class_atom_ = ::RegisterClassExW(&wc);
  if (control_class_atom_ == 0 &&
      ::GetLastError() != ERROR_CLASS_ALREADY_EXISTS) {
    return false;
  }

  control_hwnd_ = ::CreateWindowExW(
      WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE,
      names_.control_window_class.c_str(),
      names_.control_window_title.c_str(),
      WS_POPUP,
      0, 0, 0, 0,
      nullptr,
      nullptr,
      instance,
      this);
  if (control_hwnd_ == nullptr) {
    if (control_class_atom_ != 0) {
      ::UnregisterClassW(names_.control_window_class.c_str(), instance);
      control_class_atom_ = 0;
    }
    return false;
  }

  AllowActivateMessageFromLowerIntegrity(control_hwnd_, activate_message_);
  return true;
}

void SingleInstanceGuard::DestroyControlWindow() {
  if (control_hwnd_ != nullptr) {
    ::DestroyWindow(control_hwnd_);
    control_hwnd_ = nullptr;
  }
  if (control_class_atom_ != 0) {
    ::UnregisterClassW(names_.control_window_class.c_str(),
                       ::GetModuleHandleW(nullptr));
    control_class_atom_ = 0;
  }
}

HWND SingleInstanceGuard::FindControlWindow() const {
  return ::FindWindowExW(nullptr, nullptr,
                         names_.control_window_class.c_str(),
                         names_.control_window_title.c_str());
}

// static
LRESULT CALLBACK SingleInstanceGuard::ControlWndProc(
    HWND hwnd,
    UINT message,
    WPARAM wparam,
    LPARAM lparam) noexcept {
  if (message == WM_NCCREATE) {
    auto* cs = reinterpret_cast<CREATESTRUCTW*>(lparam);
    auto* self = static_cast<SingleInstanceGuard*>(cs->lpCreateParams);
    ::SetWindowLongPtrW(hwnd, GWLP_USERDATA,
                        reinterpret_cast<LONG_PTR>(self));
    return ::DefWindowProcW(hwnd, message, wparam, lparam);
  }

  auto* self = reinterpret_cast<SingleInstanceGuard*>(
      ::GetWindowLongPtrW(hwnd, GWLP_USERDATA));
  if (self != nullptr) {
    return self->HandleControlMessage(hwnd, message, wparam, lparam);
  }
  return ::DefWindowProcW(hwnd, message, wparam, lparam);
}

LRESULT SingleInstanceGuard::HandleControlMessage(HWND hwnd,
                                                    UINT message,
                                                    WPARAM wparam,
                                                    LPARAM lparam) noexcept {
  if (message == WM_NCDESTROY) {
    ::SetWindowLongPtrW(hwnd, GWLP_USERDATA, 0);
    if (control_hwnd_ == hwnd) {
      control_hwnd_ = nullptr;
    }
    return ::DefWindowProcW(hwnd, message, wparam, lparam);
  }

  if (message == WM_CLOSE) {
    // ControlWindow is an internal IPC message window; ignore external WM_CLOSE
    // so DefWindowProcW does not destroy it while primary holds the mutex.
    return 0;
  }

  if (activate_message_ != 0 && message == activate_message_) {
    if (shutting_down_) {
      return kReplyShuttingDown;
    }
    if (wparam == kCmdPing) {
      return kReplyAccepted;
    }
    if (wparam == kCmdActivate) {
      if (on_activate_) {
        on_activate_();
      }
      return kReplyAccepted;
    }
    return kReplyIgnored;
  }

  if (exit_message_ != 0 && message == exit_message_) {
    if (wparam == kCmdExit) {
      BeginShutdown();
      if (on_exit_) {
        on_exit_();
      }
      return kReplyAccepted;
    }
    return kReplyIgnored;
  }

  return ::DefWindowProcW(hwnd, message, wparam, lparam);
}

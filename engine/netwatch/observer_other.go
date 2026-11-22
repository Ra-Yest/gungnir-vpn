//go:build !windows

package netwatch

// NewPlatformBridge returns an AndroidBridge on non-Windows platforms so
// Android ConnectivityManager callbacks or manual test feeds share the same
// PlatformBridge contract.
func NewPlatformBridge() PlatformBridge {
	return NewAndroidBridge(nil)
}

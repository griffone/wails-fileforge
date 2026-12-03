//go:build !linux

package app

// EnsureAppImageDesktopIntegration is a no-op outside Linux AppImages.
func EnsureAppImageDesktopIntegration(_, _ []byte) {}

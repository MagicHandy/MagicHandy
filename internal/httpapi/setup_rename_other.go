//go:build !windows

package httpapi

func isRetryableRenameError(error) bool {
	return false
}

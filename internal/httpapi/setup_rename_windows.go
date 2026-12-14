//go:build windows

package httpapi

import (
	"errors"
	"syscall"
)

const (
	winErrSharingViolation = syscall.Errno(32)
	winErrLockViolation    = syscall.Errno(33)
)

// isRetryableRenameError reports transient Windows file-sharing errors raised
// when another handle (for example antivirus scanning or a stopping worker)
// briefly holds a file during atomic activation.
func isRetryableRenameError(err error) bool {
	return errors.Is(err, winErrSharingViolation) ||
		errors.Is(err, winErrLockViolation) ||
		errors.Is(err, syscall.ERROR_ACCESS_DENIED)
}

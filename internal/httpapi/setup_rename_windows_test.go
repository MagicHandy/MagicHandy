//go:build windows

package httpapi

import (
	"fmt"
	"os"
	"syscall"
	"testing"
)

func TestIsRetryableRenameErrorWindows(t *testing.T) {
	for _, err := range []error{
		&os.LinkError{Op: "rename", Err: syscall.Errno(32)},
		&os.LinkError{Op: "rename", Err: syscall.Errno(33)},
		fmt.Errorf("wrapped: %w", syscall.ERROR_ACCESS_DENIED),
	} {
		if !isRetryableRenameError(err) {
			t.Fatalf("isRetryableRenameError(%v) = false, want true", err)
		}
	}
	if isRetryableRenameError(os.ErrNotExist) {
		t.Fatal("isRetryableRenameError(os.ErrNotExist) = true, want false")
	}
}

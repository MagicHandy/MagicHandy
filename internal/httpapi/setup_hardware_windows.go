//go:build windows

package httpapi

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

type memoryStatusEx struct {
	dwLength                uint32
	dwMemoryLoad            uint32
	ullTotalPhys            uint64
	ullAvailPhys            uint64
	ullTotalPageFile        uint64
	ullAvailPageFile        uint64
	ullTotalVirtual         uint64
	ullAvailVirtual         uint64
	ullAvailExtendedVirtual uint64
}

var (
	kernel32DLL              = windows.NewLazySystemDLL("kernel32.dll")
	procGlobalMemoryStatusEx = kernel32DLL.NewProc("GlobalMemoryStatusEx")
	vulkanLoaderDLL          = windows.NewLazySystemDLL("vulkan-1.dll")
)

func detectSystemRAMMiB() int {
	var status memoryStatusEx
	status.dwLength = uint32(unsafe.Sizeof(status))
	ret, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&status))) // #nosec G103 -- standard Win32 GlobalMemoryStatusEx call.
	if ret == 0 || status.ullTotalPhys == 0 {
		return 0
	}
	return int(status.ullTotalPhys / (1024 * 1024)) //nolint:gosec // system RAM in MiB fits safely in int on 64-bit platforms.
}

func detectVulkanLoader() bool {
	return vulkanLoaderDLL.Load() == nil
}

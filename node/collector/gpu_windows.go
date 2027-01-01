//go:build windows

package collector

// DXGI enumeration adapted from komari-agent (MIT, see THIRD_PARTY_NOTICES.md).

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const nvidiaVendorID = 0x10de

// gpuVendorIDs are real GPU vendors. Hyper-V, VMware, remote desktop and the
// basic display driver carry other IDs.
var gpuVendorIDs = map[uint32]bool{
	nvidiaVendorID: true,
	0x1002:         true, // AMD
	0x8086:         true, // Intel
	0x1ed5:         true, // Moore Threads
	0x5143:         true, // Qualcomm
	0x4d4f4351:     true, // Qualcomm's Windows on ARM drivers ("QCOM")
}

var (
	createDXGIFactory1 = windows.NewLazySystemDLL("dxgi.dll").NewProc("CreateDXGIFactory1")

	gdi32        = windows.NewLazySystemDLL("gdi32.dll")
	openAdapter  = gdi32.NewProc("D3DKMTOpenAdapterFromLuid")
	queryAdapter = gdi32.NewProc("D3DKMTQueryAdapterInfo")
	closeAdapter = gdi32.NewProc("D3DKMTCloseAdapter")

	iidDXGIFactory1 = windows.GUID{Data1: 0x770aae78, Data2: 0xf26f, Data3: 0x4dba,
		Data4: [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
)

// Method positions in the COM vtables.
const (
	comRelease           = 2
	factoryEnumAdapters1 = 12
	adapterGetDesc1      = 10
)

const (
	maxAdapters     = 64
	adapterSoftware = 1 << 1 // DXGI_ADAPTER_FLAG_SOFTWARE

	queryAdapterType      = 15     // KMTQAITYPE_ADAPTERTYPE
	indirectDisplayDevice = 1 << 6 // D3DKMT_ADAPTERTYPE.IndirectDisplayDevice
)

// adapterDesc is DXGI_ADAPTER_DESC1.
type adapterDesc struct {
	Description                       [128]uint16
	VendorID, DeviceID, SubSysID, Rev uint32
	VideoMemory, SystemMemory, Shared uintptr
	LUID                              windows.LUID
	Flags                             uint32
}

// comCall invokes a method of a COM object by its vtable position.
//
//go:uintptrescapes
func comCall(obj unsafe.Pointer, method int, args ...uintptr) uintptr {
	vtable := *(**[32]uintptr)(obj)
	ret, _, _ := syscall.SyscallN(vtable[method], append([]uintptr{uintptr(obj)}, args...)...)
	return ret
}

func detectGPUs() []gpuCard {
	if createDXGIFactory1.Find() != nil {
		return nil
	}
	var factory unsafe.Pointer
	hr, _, _ := createDXGIFactory1.Call(uintptr(unsafe.Pointer(&iidDXGIFactory1)), uintptr(unsafe.Pointer(&factory)))
	if hr != 0 || factory == nil {
		return nil
	}
	defer comCall(factory, comRelease)

	var cards []gpuCard
	seen := map[windows.LUID]bool{}
	for i := uintptr(0); i < maxAdapters && len(cards) < maxGPUs; i++ {
		var adapter unsafe.Pointer
		if comCall(factory, factoryEnumAdapters1, i, uintptr(unsafe.Pointer(&adapter))) != 0 || adapter == nil {
			break // DXGI_ERROR_NOT_FOUND past the last adapter
		}
		var desc adapterDesc
		hr := comCall(adapter, adapterGetDesc1, uintptr(unsafe.Pointer(&desc)))
		comCall(adapter, comRelease)
		if hr != 0 || desc.Flags&adapterSoftware != 0 || !gpuVendorIDs[desc.VendorID] ||
			seen[desc.LUID] || indirectDisplay(desc.LUID) {
			continue
		}
		seen[desc.LUID] = true
		cards = append(cards, gpuCard{
			name:   truncateUTF8(windows.UTF16ToString(desc.Description[:]), maxGPUNameBytes),
			nvidia: desc.VendorID == nvidiaVendorID,
		})
	}
	return cards
}

// indirectDisplay spots the virtual monitors remote-control software installs.
// DXGI lists them as adapters with the name and vendor of the card behind them.
func indirectDisplay(luid windows.LUID) bool {
	if openAdapter.Find() != nil || queryAdapter.Find() != nil || closeAdapter.Find() != nil {
		return false
	}
	open := struct {
		LUID   windows.LUID
		Handle uint32
	}{LUID: luid}
	if status, _, _ := openAdapter.Call(uintptr(unsafe.Pointer(&open))); status != 0 {
		return false
	}
	defer closeAdapter.Call(uintptr(unsafe.Pointer(&open.Handle)))

	var kind uint32
	query := struct {
		Handle, Type uint32
		Data         unsafe.Pointer
		Size         uint32
	}{open.Handle, queryAdapterType, unsafe.Pointer(&kind), uint32(unsafe.Sizeof(kind))}
	status, _, _ := queryAdapter.Call(uintptr(unsafe.Pointer(&query)))
	return status == 0 && kind&indirectDisplayDevice != 0
}

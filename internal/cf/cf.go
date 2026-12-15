//go:build windows

package cf

import (
	"strings"
	"syscall"
	"unsafe"
)

const (
	kCFStringEncodingUTF8 = 0x08000100
	kCFNumberSInt32Type   = 3
	kCFNumberSInt64Type   = 4
)

var (
	modKernel32                    = syscall.NewLazyDLL("kernel32.dll")
	procRtlMoveMemory              = modKernel32.NewProc("RtlMoveMemory")
	modCF                          *syscall.LazyDLL
	procCFRelease                  *syscall.LazyProc
	procCFRetain                   *syscall.LazyProc
	procCFEqual                    *syscall.LazyProc
	procCFCopyDescription          *syscall.LazyProc
	procCFStringCreateWithCString  *syscall.LazyProc
	procCFStringGetCString         *syscall.LazyProc
	procCFStringGetLength          *syscall.LazyProc
	procCFDictionaryCreateMutable  *syscall.LazyProc
	procCFDictionarySetValue       *syscall.LazyProc
	procCFDictionaryGetValue       *syscall.LazyProc
	procCFNumberGetValue           *syscall.LazyProc
	procCFRunLoopGetCurrent        *syscall.LazyProc
	procCFRunLoopRun               *syscall.LazyProc
	procCFRunLoopStop              *syscall.LazyProc
	procCFErrorCopyDescription     *syscall.LazyProc
	procCFURLCreateWithFSPath      *syscall.LazyProc
	procKCFTypeDictKeyCallBacks    *syscall.LazyProc
	procKCFTypeDictValueCallBacks  *syscall.LazyProc
	procKCFBooleanTrue             *syscall.LazyProc
	procKCFBooleanFalse            *syscall.LazyProc
)

func Init(dllPath string) error {
	modCF = syscall.NewLazyDLL(dllPath)
	if err := modCF.Load(); err != nil {
		return err
	}
	procCFRelease = modCF.NewProc("CFRelease")
	procCFRetain = modCF.NewProc("CFRetain")
	procCFEqual = modCF.NewProc("CFEqual")
	procCFCopyDescription = modCF.NewProc("CFCopyDescription")
	procCFStringCreateWithCString = modCF.NewProc("CFStringCreateWithCString")
	procCFStringGetCString = modCF.NewProc("CFStringGetCString")
	procCFStringGetLength = modCF.NewProc("CFStringGetLength")
	procCFDictionaryCreateMutable = modCF.NewProc("CFDictionaryCreateMutable")
	procCFDictionarySetValue = modCF.NewProc("CFDictionarySetValue")
	procCFDictionaryGetValue = modCF.NewProc("CFDictionaryGetValue")
	procCFNumberGetValue = modCF.NewProc("CFNumberGetValue")
	procCFRunLoopGetCurrent = modCF.NewProc("CFRunLoopGetCurrent")
	procCFRunLoopRun = modCF.NewProc("CFRunLoopRun")
	procCFRunLoopStop = modCF.NewProc("CFRunLoopStop")
	procCFErrorCopyDescription = modCF.NewProc("CFErrorCopyDescription")
	procCFURLCreateWithFSPath = modCF.NewProc("CFURLCreateWithFileSystemPath")
	procKCFTypeDictKeyCallBacks = modCF.NewProc("kCFTypeDictionaryKeyCallBacks")
	procKCFTypeDictValueCallBacks = modCF.NewProc("kCFTypeDictionaryValueCallBacks")
	procKCFBooleanTrue = modCF.NewProc("kCFBooleanTrue")
	procKCFBooleanFalse = modCF.NewProc("kCFBooleanFalse")
	return nil
}

func Release(ref uintptr) {
	if ref != 0 {
		procCFRelease.Call(ref)
	}
}

func Retain(ref uintptr) uintptr {
	if ref == 0 {
		return 0
	}
	r, _, _ := procCFRetain.Call(ref)
	return r
}

func Equal(a, b uintptr) bool {
	if a == 0 || b == 0 {
		return a == b
	}
	r, _, _ := procCFEqual.Call(a, b)
	return byte(r) != 0
}

func String(s string) uintptr {
	b := append([]byte(s), 0)
	r, _, _ := procCFStringCreateWithCString.Call(0, uintptr(unsafe.Pointer(&b[0])), kCFStringEncodingUTF8)
	return r
}

func URLFromWindowsPath(path string, isDir bool) uintptr {
	s := String(path)
	if s == 0 {
		return 0
	}
	defer Release(s)
	var dirFlag uintptr
	if isDir {
		dirFlag = 1
	}
	u, _, _ := procCFURLCreateWithFSPath.Call(0, s, 2, dirFlag)
	return u
}

func GoString(ref uintptr) string {
	if ref == 0 {
		return ""
	}
	n, _, _ := procCFStringGetLength.Call(ref)
	size := int(n)*4 + 16
	if size < 256 {
		size = 256
	}
	buf := make([]byte, size)
	ok, _, _ := procCFStringGetCString.Call(ref, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), kCFStringEncodingUTF8)
	if byte(ok) == 0 {
		return ""
	}
	return strings.TrimRight(string(buf), "\x00")
}

func Describe(ref uintptr) string {
	if ref == 0 {
		return ""
	}
	d, _, _ := procCFCopyDescription.Call(ref)
	if d == 0 {
		return ""
	}
	defer Release(d)
	return GoString(d)
}

func ErrorDescription(errRef uintptr) string {
	if errRef == 0 {
		return ""
	}
	if err := procCFErrorCopyDescription.Find(); err == nil {
		d, _, _ := procCFErrorCopyDescription.Call(errRef)
		if d != 0 {
			defer Release(d)
			s := GoString(d)
			if s != "" {
				return s
			}
		}
	}
	return Describe(errRef)
}

func DictCreateMutable() uintptr {
	r, _, _ := procCFDictionaryCreateMutable.Call(0, 0, procKCFTypeDictKeyCallBacks.Addr(), procKCFTypeDictValueCallBacks.Addr())
	return r
}

func DictSet(dict, key, val uintptr) {
	if dict != 0 && key != 0 && val != 0 {
		procCFDictionarySetValue.Call(dict, key, val)
	}
}

func DictSetString(dict uintptr, key, val string) {
	k := String(key)
	v := String(val)
	defer Release(k)
	defer Release(v)
	DictSet(dict, k, v)
}

func Boolean(v bool) uintptr {
	p := procKCFBooleanFalse
	if v {
		p = procKCFBooleanTrue
	}
	if p == nil {
		return 0
	}
	if err := p.Find(); err != nil {
		return 0
	}
	var ref uintptr
	_, _, _ = procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&ref)), p.Addr(), unsafe.Sizeof(ref))
	return ref
}

func DictSetBool(dict uintptr, key string, val bool) {
	b := Boolean(val)
	if b == 0 {
		return
	}
	k := String(key)
	defer Release(k)
	DictSet(dict, k, b)
}

func DictGet(dict, key uintptr) uintptr {
	if dict == 0 || key == 0 {
		return 0
	}
	r, _, _ := procCFDictionaryGetValue.Call(dict, key)
	return r
}

func DictGetByKey(dict uintptr, key string) uintptr {
	k := String(key)
	defer Release(k)
	return DictGet(dict, k)
}

func NumberInt(ref uintptr) (int64, bool) {
	if ref == 0 {
		return 0, false
	}
	var val int64
	ok, _, _ := procCFNumberGetValue.Call(ref, kCFNumberSInt64Type, uintptr(unsafe.Pointer(&val)))
	if byte(ok) != 0 {
		return val, true
	}
	var val32 int32
	ok, _, _ = procCFNumberGetValue.Call(ref, kCFNumberSInt32Type, uintptr(unsafe.Pointer(&val32)))
	if byte(ok) != 0 {
		return int64(val32), true
	}
	return 0, false
}

func RunLoopCurrent() uintptr {
	r, _, _ := procCFRunLoopGetCurrent.Call()
	return r
}

func RunLoopRun() {
	procCFRunLoopRun.Call()
}

func RunLoopStop(rl uintptr) {
	if rl != 0 {
		procCFRunLoopStop.Call(rl)
	}
}

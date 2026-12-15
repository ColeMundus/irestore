//go:build windows

package mobiledevice

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/colemundus/irestore/internal/cf"
	"github.com/colemundus/irestore/internal/version"
)

const DefaultAMDSDir = `C:\Program Files\Common Files\Apple\Mobile Device Support`

type RestoreMode string

const (
	RestoreModeErase  RestoreMode = "Erase"
	RestoreModeUpdate RestoreMode = "Update"
)

type DeviceInfo struct {
	State         int32  `json:"state"`
	StateName     string `json:"state_name"`
	ECID          uint64 `json:"ecid"`
	ECIDHex       string `json:"ecid_hex"`
	ChipID        uint32 `json:"chip_id"`
	ChipIDHex     string `json:"chip_id_hex"`
	BoardID       uint32 `json:"board_id"`
	BoardIDHex    string `json:"board_id_hex"`
	ProductID     uint32 `json:"product_id"`
	ProductType   uint32 `json:"product_type"`
	LocationID    uint32 `json:"location_id"`
	SerialNumber  string `json:"serial_number"`
	ProductString string `json:"product_string,omitempty"`
}

type ProgressEvent struct {
	Status          string `json:"status"`
	Operation       int64  `json:"operation"`
	Progress        int64  `json:"progress"`
	OverallProgress int64  `json:"overall_progress"`
	DeviceState     int64  `json:"device_state"`
	ErrorText       string `json:"error_text,omitempty"`
	Raw             string `json:"raw,omitempty"`
}

var (
	modKernel32                                   = syscall.NewLazyDLL("kernel32.dll")
	procSetDllDirectoryW                          = modKernel32.NewProc("SetDllDirectoryW")
	procLoadLibraryW                              = modKernel32.NewProc("LoadLibraryW")
	modMD                                         *syscall.LazyDLL
	procAMRestoreSetLogLevel                      *syscall.LazyProc
	procAMRestoreEnableFileLogging                *syscall.LazyProc
	procAMRestoreDisableFileLogging               *syscall.LazyProc
	procAMRestoreCreateDefaultOptions             *syscall.LazyProc
	procAMRestorableDeviceRegisterForNotifications *syscall.LazyProc
	procAMRestorableDeviceUnregisterNotifications  *syscall.LazyProc
	procAMRestorableDeviceGetState                *syscall.LazyProc
	procAMRestorableDeviceGetECID                 *syscall.LazyProc
	procAMRestorableDeviceGetChipID               *syscall.LazyProc
	procAMRestorableDeviceGetBoardID              *syscall.LazyProc
	procAMRestorableDeviceGetProductID            *syscall.LazyProc
	procAMRestorableDeviceGetProductType          *syscall.LazyProc
	procAMRestorableDeviceGetLocationID           *syscall.LazyProc
	procAMRestorableDeviceCopySerialNumber        *syscall.LazyProc
	procAMRestorableDeviceCopyProductString       *syscall.LazyProc
	procAMRestorableDeviceCopyDefaultRestoreOpts  *syscall.LazyProc
	procAMRestorableDeviceRestore                 *syscall.LazyProc
	procAMRestorableEnableLogStreaming            *syscall.LazyProc
	procAMRestorableDeviceCopyRecoveryModeDevice  *syscall.LazyProc
	procAMRecoveryModeDeviceSetAutoBoot           *syscall.LazyProc
	procAMRecoveryModeDeviceReboot                *syscall.LazyProc
	initOnce                                      sync.Once
	initErr                                       error
	loadedDir                                     string
)

func ResolveAMDSDir(override string) (string, error) {
	candidates := []string{}
	if override != "" {
		candidates = append(candidates, override)
	} else {
		if env := os.Getenv("IRESTORE_AMDS_DIR"); env != "" {
			candidates = append(candidates, env)
		}
		candidates = append(candidates, DefaultAMDSDir)
	}
	for _, dir := range candidates {
		md := filepath.Join(dir, "MobileDevice.dll")
		cfDLL := filepath.Join(dir, "CoreFoundation.dll")
		if _, err := os.Stat(md); err == nil {
			if _, err2 := os.Stat(cfDLL); err2 == nil {
				return dir, nil
			}
		}
	}
	return "", fmt.Errorf("MobileDevice.dll and CoreFoundation.dll not found in %v", candidates)
}

func Init(amdsDir string) (string, error) {
	initOnce.Do(func() {
		var dir string
		dir, initErr = ResolveAMDSDir(amdsDir)
		if initErr != nil {
			return
		}
		loadedDir = dir
		dirPtr, err := syscall.UTF16PtrFromString(dir)
		if err != nil {
			initErr = err
			return
		}
		r, _, callErr := procSetDllDirectoryW.Call(uintptr(unsafe.Pointer(dirPtr)))
		if r == 0 {
			initErr = fmt.Errorf("SetDllDirectoryW(%s): %w", dir, callErr)
			return
		}
		cfPath := filepath.Join(dir, "CoreFoundation.dll")
		cfPtr, err := syscall.UTF16PtrFromString(cfPath)
		if err != nil {
			initErr = err
			return
		}
		hCF, _, loadCFErr := procLoadLibraryW.Call(uintptr(unsafe.Pointer(cfPtr)))
		if hCF == 0 {
			initErr = fmt.Errorf("LoadLibraryW(%s): %w", cfPath, loadCFErr)
			return
		}
		if initErr = cf.Init(cfPath); initErr != nil {
			return
		}
		mdPath := filepath.Join(dir, "MobileDevice.dll")
		mdPtr, err := syscall.UTF16PtrFromString(mdPath)
		if err != nil {
			initErr = err
			return
		}
		hMD, _, loadMDErr := procLoadLibraryW.Call(uintptr(unsafe.Pointer(mdPtr)))
		if hMD == 0 {
			initErr = fmt.Errorf("LoadLibraryW(%s): %w", mdPath, loadMDErr)
			return
		}
		modMD = syscall.NewLazyDLL(mdPath)
		if initErr = modMD.Load(); initErr != nil {
			return
		}
		procAMRestoreSetLogLevel = modMD.NewProc("AMRestoreSetLogLevel")
		procAMRestoreEnableFileLogging = modMD.NewProc("AMRestoreEnableFileLogging")
		procAMRestoreDisableFileLogging = modMD.NewProc("AMRestoreDisableFileLogging")
		procAMRestoreCreateDefaultOptions = modMD.NewProc("AMRestoreCreateDefaultOptions")
		procAMRestorableDeviceRegisterForNotifications = modMD.NewProc("AMRestorableDeviceRegisterForNotifications")
		procAMRestorableDeviceUnregisterNotifications = modMD.NewProc("AMRestorableDeviceUnregisterForNotifications")
		procAMRestorableDeviceGetState = modMD.NewProc("AMRestorableDeviceGetState")
		procAMRestorableDeviceGetECID = modMD.NewProc("AMRestorableDeviceGetECID")
		procAMRestorableDeviceGetChipID = modMD.NewProc("AMRestorableDeviceGetChipID")
		procAMRestorableDeviceGetBoardID = modMD.NewProc("AMRestorableDeviceGetBoardID")
		procAMRestorableDeviceGetProductID = modMD.NewProc("AMRestorableDeviceGetProductID")
		procAMRestorableDeviceGetProductType = modMD.NewProc("AMRestorableDeviceGetProductType")
		procAMRestorableDeviceGetLocationID = modMD.NewProc("AMRestorableDeviceGetLocationID")
		procAMRestorableDeviceCopySerialNumber = modMD.NewProc("AMRestorableDeviceCopySerialNumber")
		procAMRestorableDeviceCopyProductString = modMD.NewProc("AMRestorableDeviceCopyProductString")
		procAMRestorableDeviceCopyDefaultRestoreOpts = modMD.NewProc("AMRestorableDeviceCopyDefaultRestoreOptions")
		procAMRestorableDeviceRestore = modMD.NewProc("AMRestorableDeviceRestore")
		procAMRestorableEnableLogStreaming = modMD.NewProc("AMRestorableEnableLogStreaming")
		procAMRestorableDeviceCopyRecoveryModeDevice = modMD.NewProc("AMRestorableDeviceCopyRecoveryModeDevice")
		procAMRecoveryModeDeviceSetAutoBoot = modMD.NewProc("AMRecoveryModeDeviceSetAutoBoot")
		procAMRecoveryModeDeviceReboot = modMD.NewProc("AMRecoveryModeDeviceReboot")
	})
	return loadedDir, initErr
}

func StateName(state int32) string {
	switch state {
	case 1:
		return "DFU"
	case 2:
		return "Recovery"
	case 3:
		return "RestoreOS"
	case 4:
		return "BootedOS"
	default:
		return fmt.Sprintf("Unknown(%d)", state)
	}
}

func readDeviceInfo(dev uintptr) DeviceInfo {
	st, _, _ := procAMRestorableDeviceGetState.Call(dev)
	ecid, _, _ := procAMRestorableDeviceGetECID.Call(dev)
	chip, _, _ := procAMRestorableDeviceGetChipID.Call(dev)
	board, _, _ := procAMRestorableDeviceGetBoardID.Call(dev)
	prodID, _, _ := procAMRestorableDeviceGetProductID.Call(dev)
	prodType, _, _ := procAMRestorableDeviceGetProductType.Call(dev)
	locID, _, _ := procAMRestorableDeviceGetLocationID.Call(dev)

	snRef, _, _ := procAMRestorableDeviceCopySerialNumber.Call(dev)
	sn := cf.GoString(snRef)
	cf.Release(snRef)

	psRef, _, _ := procAMRestorableDeviceCopyProductString.Call(dev)
	ps := cf.GoString(psRef)
	cf.Release(psRef)

	state32 := int32(st)
	return DeviceInfo{
		State:         state32,
		StateName:     StateName(state32),
		ECID:          uint64(ecid),
		ECIDHex:       fmt.Sprintf("0x%016X", uint64(ecid)),
		ChipID:        uint32(chip),
		ChipIDHex:     fmt.Sprintf("0x%X", uint32(chip)),
		BoardID:       uint32(board),
		BoardIDHex:    fmt.Sprintf("0x%X", uint32(board)),
		ProductID:     uint32(prodID),
		ProductType:   uint32(prodType),
		LocationID:    uint32(locID),
		SerialNumber:  sn,
		ProductString: ps,
	}
}

func Discover(amdsDir string, wait time.Duration) ([]DeviceInfo, error) {
	if _, err := Init(amdsDir); err != nil {
		return nil, err
	}
	if wait <= 0 {
		wait = 2 * time.Second
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var mu sync.Mutex
	seen := make(map[uint64]DeviceInfo)

	cb := syscall.NewCallback(func(dev uintptr, eventType uintptr, userInfo uintptr) uintptr {
		if dev == 0 {
			return 0
		}
		ev := int32(eventType)
		info := readDeviceInfo(dev)
		mu.Lock()
		if ev == 0 {
			seen[info.ECID] = info
		} else if ev == 1 {
			delete(seen, info.ECID)
		}
		mu.Unlock()
		return 0
	})

	var cfErr uintptr
	clientID, _, _ := procAMRestorableDeviceRegisterForNotifications.Call(cb, 0, uintptr(unsafe.Pointer(&cfErr)))
	if int32(clientID) <= 0 {
		msg := cf.ErrorDescription(cfErr)
		cf.Release(cfErr)
		return nil, fmt.Errorf("AMRestorableDeviceRegisterForNotifications failed: %s", msg)
	}
	defer procAMRestorableDeviceUnregisterNotifications.Call(clientID)

	rl := cf.RunLoopCurrent()
	timer := time.AfterFunc(wait, func() {
		cf.RunLoopStop(rl)
	})
	defer timer.Stop()

	cf.RunLoopRun()

	mu.Lock()
	defer mu.Unlock()
	out := make([]DeviceInfo, 0, len(seen))
	for _, d := range seen {
		out = append(out, d)
	}
	return out, nil
}

func acquireDeviceByECID(targetECID uint64, timeout time.Duration, trace func(string, ...any)) (uintptr, func(), error) {
	foundCh := make(chan uintptr, 1)
	notifyCB := syscall.NewCallback(func(dev uintptr, eventType uintptr, userInfo uintptr) uintptr {
		if dev == 0 {
			return 0
		}
		ev := int32(eventType)
		info := readDeviceInfo(dev)
		if trace != nil {
			trace("notifyCB fired: ev=%d ecid=%s state=%s", ev, info.ECIDHex, info.StateName)
		}
		if ev != 0 || info.ECID != targetECID {
			return 0
		}
		retained := cf.Retain(dev)
		select {
		case foundCh <- retained:
		default:
			cf.Release(retained)
		}
		return 0
	})

	var regErr uintptr
	clientID, _, _ := procAMRestorableDeviceRegisterForNotifications.Call(notifyCB, 0, uintptr(unsafe.Pointer(&regErr)))
	if int32(clientID) <= 0 {
		msg := cf.ErrorDescription(regErr)
		cf.Release(regErr)
		return 0, func() {}, fmt.Errorf("AMRestorableDeviceRegisterForNotifications failed: %s", msg)
	}

	var foundDev uintptr
	select {
	case foundDev = <-foundCh:
	case <-time.After(timeout):
		procAMRestorableDeviceUnregisterNotifications.Call(clientID)
		runtime.KeepAlive(notifyCB)
		return 0, func() {}, fmt.Errorf("timed out waiting for device 0x%016X", targetECID)
	}

	cleanup := func() {
		cf.Release(foundDev)
		procAMRestorableDeviceUnregisterNotifications.Call(clientID)
		runtime.KeepAlive(notifyCB)
	}
	return foundDev, cleanup, nil
}

func EraseRestore(amdsDir string, targetECID uint64, bundleDir string, logPath string, verbose bool, onProgress func(ProgressEvent)) error {
	return Restore(amdsDir, targetECID, bundleDir, RestoreModeErase, logPath, verbose, onProgress)
}

func Restore(amdsDir string, targetECID uint64, bundleDir string, mode RestoreMode, logPath string, verbose bool, onProgress func(ProgressEvent)) error {
	if _, err := Init(amdsDir); err != nil {
		return err
	}

	trace := func(format string, args ...any) {
		if verbose {
			fmt.Fprintf(os.Stderr, "[irestore] "+format+"\n", args...)
		}
	}

	trace("enabling logging -> %s", logPath)
	if verbose {
		procAMRestoreSetLogLevel.Call(10)
		procAMRestorableEnableLogStreaming.Call(1)
	} else {
		procAMRestoreSetLogLevel.Call(5)
	}
	if logPath != "" {
		if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
			return err
		}
		b := append([]byte(logPath), 0)
		procAMRestoreEnableFileLogging.Call(uintptr(unsafe.Pointer(&b[0])))
		defer procAMRestoreDisableFileLogging.Call()
	}

	foundDev, releaseDev, err := acquireDeviceByECID(targetECID, 10*time.Second, trace)
	if err != nil {
		return err
	}
	defer releaseDev()

	trace("device acquired: 0x%X; building restore options", foundDev)
	opts, _, _ := procAMRestorableDeviceCopyDefaultRestoreOpts.Call(foundDev)
	if opts == 0 {
		opts, _, _ = procAMRestoreCreateDefaultOptions.Call(0)
	}
	if opts == 0 {
		return fmt.Errorf("failed to create default restore options")
	}
	defer cf.Release(opts)

	if mode == RestoreModeUpdate {
		cf.DictSetString(opts, "RestoreBehavior", "Update")
		cf.DictSetString(opts, "AuthInstallRestoreBehavior", "Update")
		cf.DictSetBool(opts, "CreateFilesystemPartitions", false)
	} else {
		cf.DictSetString(opts, "RestoreBehavior", "Erase")
		cf.DictSetString(opts, "AuthInstallRestoreBehavior", "Erase")
	}
	cf.DictSetString(opts, "RestoreBundlePath", bundleDir)
	cf.DictSetString(opts, "SourceRestoreBundlePath", bundleDir)
	cf.DictSetString(opts, "iTunesVersion", "irestore/"+version.Version)

	if verbose {
		trace("options=%s", cf.Describe(opts))
	}

	firstEventCh := make(chan struct{}, 1)
	doneCh := make(chan error, 1)
	var firstOnce sync.Once
	var doneOnce sync.Once

	progCB := syscall.NewCallback(func(dev uintptr, data uintptr, userInfo uintptr) uintptr {
		if data == 0 {
			return 0
		}
		if cf.DictGetByKey(data, "LogData") != 0 {
			return 0
		}
		firstOnce.Do(func() { close(firstEventCh) })

		status := cf.GoString(cf.DictGetByKey(data, "Status"))
		op, _ := cf.NumberInt(cf.DictGetByKey(data, "Operation"))
		prog, hasProg := cf.NumberInt(cf.DictGetByKey(data, "Progress"))
		if !hasProg {
			prog = -1
		}
		overall, hasOverall := cf.NumberInt(cf.DictGetByKey(data, "OverallProgress"))
		if !hasOverall {
			overall = -1
		}
		devState, _ := cf.NumberInt(cf.DictGetByKey(data, "DeviceState"))
		errRef := cf.DictGetByKey(data, "Error")
		errText := cf.ErrorDescription(errRef)
		var raw string
		if verbose {
			raw = cf.Describe(data)
		}

		if onProgress != nil {
			onProgress(ProgressEvent{
				Status:          status,
				Operation:       op,
				Progress:        prog,
				OverallProgress: overall,
				DeviceState:     devState,
				ErrorText:       errText,
				Raw:             raw,
			})
		}

		switch status {
		case "Successful":
			doneOnce.Do(func() { doneCh <- nil })
		case "Failed":
			if errText == "" {
				errText = "restore failed"
			}
			if detail := extractTSSFailure(logPath); detail != "" {
				errText = fmt.Sprintf("%s (%s)", errText, detail)
			}
			doneOnce.Do(func() { doneCh <- fmt.Errorf("%s", errText) })
		}
		return 0
	})

	callDoneCh := make(chan struct{})
	trace("calling AMRestorableDeviceRestore")
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		procAMRestorableDeviceRestore.Call(foundDev, opts, progCB, 0)
		trace("AMRestorableDeviceRestore returned")
		close(callDoneCh)
	}()

	select {
	case err := <-doneCh:
		runtime.KeepAlive(progCB)
		return err
	case <-firstEventCh:
		err := <-doneCh
		runtime.KeepAlive(progCB)
		return err
	case <-time.After(30 * time.Second):
		returned := false
		select {
		case <-callDoneCh:
			returned = true
		default:
		}
		runtime.KeepAlive(progCB)
		return fmt.Errorf("no restore progress received within 30s (AMRestorableDeviceRestore returned=%v); check %s", returned, logPath)
	}
}

func ExitRecovery(amdsDir string, targetECID uint64) error {
	if _, err := Init(amdsDir); err != nil {
		return err
	}
	foundDev, releaseDev, err := acquireDeviceByECID(targetECID, 10*time.Second, nil)
	if err != nil {
		return err
	}
	defer releaseDev()

	info := readDeviceInfo(foundDev)
	if info.State != 2 {
		return fmt.Errorf("device %s (%s) is in %s mode, not Recovery mode", info.SerialNumber, info.ECIDHex, info.StateName)
	}

	recDev, _, _ := procAMRestorableDeviceCopyRecoveryModeDevice.Call(foundDev)
	if recDev == 0 {
		return fmt.Errorf("AMRestorableDeviceCopyRecoveryModeDevice returned null")
	}
	defer cf.Release(recDev)

	r1, _, _ := procAMRecoveryModeDeviceSetAutoBoot.Call(recDev, 1)
	if int32(r1) != 0 {
		return fmt.Errorf("AMRecoveryModeDeviceSetAutoBoot failed with code %d", int32(r1))
	}

	r2, _, _ := procAMRecoveryModeDeviceReboot.Call(recDev)
	if int32(r2) != 0 {
		return fmt.Errorf("AMRecoveryModeDeviceReboot failed with code %d", int32(r2))
	}
	return nil
}

func extractTSSFailure(logPath string) string {
	if logPath == "" {
		return ""
	}
	f, err := os.Open(logPath)
	if err != nil {
		return ""
	}
	defer f.Close()

	var last string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if idx := strings.Index(line, "cached server error text:"); idx >= 0 {
			last = strings.TrimSpace(line[idx+len("cached server error text:"):])
		} else if idx := strings.Index(line, "tss_submit_job: error from server="); idx >= 0 {
			last = strings.TrimSpace(line[idx+len("tss_submit_job: error from server="):])
		}
	}
	if last == "" {
		return ""
	}
	if strings.Contains(last, "(3194)") || strings.HasPrefix(last, "94 ") {
		return last + " - build is no longer signed by Apple; run 'irestore ipsw download' for a signed IPSW"
	}
	return last
}

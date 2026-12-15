//go:build windows

package backend

import (
	"net"
	"os"
	"runtime"
	"time"

	"github.com/colemundus/irestore/internal/ipsw"
	"github.com/colemundus/irestore/internal/mobiledevice"
)

type windowsBackend struct {
	amdsDir string
}

func Default(amdsDir string) Backend {
	return &windowsBackend{amdsDir: amdsDir}
}

func (b *windowsBackend) Name() string {
	return "amds-windows"
}

func (b *windowsBackend) Discover(wait time.Duration) ([]DeviceInfo, error) {
	devs, err := mobiledevice.Discover(b.amdsDir, wait)
	if err != nil {
		return nil, err
	}
	out := make([]DeviceInfo, 0, len(devs))
	for _, d := range devs {
		out = append(out, DeviceInfo{
			State:         d.State,
			StateName:     d.StateName,
			ECID:          d.ECID,
			ECIDHex:       d.ECIDHex,
			ChipID:        d.ChipID,
			ChipIDHex:     d.ChipIDHex,
			BoardID:       d.BoardID,
			BoardIDHex:    d.BoardIDHex,
			ProductID:     d.ProductID,
			ProductType:   d.ProductType,
			LocationID:    d.LocationID,
			SerialNumber:  d.SerialNumber,
			ProductString: d.ProductString,
		})
	}
	return out, nil
}

func (b *windowsBackend) Restore(req RestoreRequest, onProgress func(ProgressEvent)) error {
	mdMode := mobiledevice.RestoreModeErase
	if req.Mode == RestoreModeUpdate {
		mdMode = mobiledevice.RestoreModeUpdate
	}
	var cb func(mobiledevice.ProgressEvent)
	if onProgress != nil {
		cb = func(ev mobiledevice.ProgressEvent) {
			onProgress(ProgressEvent{
				Status:          ev.Status,
				Operation:       ev.Operation,
				Progress:        ev.Progress,
				OverallProgress: ev.OverallProgress,
				DeviceState:     ev.DeviceState,
				ErrorText:       ev.ErrorText,
				Raw:             ev.Raw,
			})
		}
	}
	return mobiledevice.Restore(b.amdsDir, req.ECID, req.BundleDir, mdMode, req.LogPath, req.Verbose, cb)
}

func (b *windowsBackend) ExitRecovery(ecid uint64) error {
	return mobiledevice.ExitRecovery(b.amdsDir, ecid)
}

func (b *windowsBackend) Doctor() DoctorReport {
	driverCandidates := []string{
		`C:\Windows\System32\drivers\usbaapl64.sys`,
		`C:\Windows\System32\drivers\AppleKmdfFilter.sys`,
		`C:\Windows\System32\drivers\AppleLowerFilter.sys`,
	}
	rep := DoctorReport{
		BackendName: b.Name(),
		Platform:    runtime.GOOS + "/" + runtime.GOARCH,
		Supported:   true,
		DriverPath:  driverCandidates[0],
	}

	for _, candidate := range driverCandidates {
		if _, err := os.Stat(candidate); err == nil {
			rep.DriverPath = candidate
			rep.DriverOK = true
			break
		}
	}

	conn, err := net.DialTimeout("tcp", "127.0.0.1:27015", 1*time.Second)
	if err == nil {
		rep.AMDSPortOK = true
		conn.Close()
	} else {
		rep.AMDSPortErr = err.Error()
	}

	loadedDir, err := mobiledevice.Init(b.amdsDir)
	if err != nil {
		rep.AMDSError = err.Error()
	} else {
		rep.AMDSDir = loadedDir
		devs, derr := b.Discover(2 * time.Second)
		if derr != nil {
			rep.DevicesErr = derr.Error()
		} else {
			rep.Devices = devs
		}
	}

	rep.CachedIPSWs = ipsw.FindCached()
	return rep
}

func StateName(state int32) string {
	return mobiledevice.StateName(state)
}

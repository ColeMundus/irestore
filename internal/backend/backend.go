package backend

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/colemundus/irestore/internal/ipsw"
)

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

type RestoreRequest struct {
	ECID      uint64
	BundleDir string
	Mode      RestoreMode
	LogPath   string
	Verbose   bool
}

type DoctorReport struct {
	BackendName string            `json:"backend_name"`
	Platform    string            `json:"platform"`
	Supported   bool              `json:"supported"`
	AMDSDir     string            `json:"amds_dir,omitempty"`
	AMDSError   string            `json:"amds_error,omitempty"`
	DriverPath  string            `json:"driver_path,omitempty"`
	DriverOK    bool              `json:"driver_ok"`
	AMDSPortOK  bool              `json:"amds_port_ok"`
	AMDSPortErr string            `json:"amds_port_error,omitempty"`
	Devices     []DeviceInfo      `json:"devices"`
	DevicesErr  string            `json:"devices_error,omitempty"`
	CachedIPSWs []ipsw.CachedIPSW `json:"cached_ipsws"`
}

type Backend interface {
	Name() string
	Discover(wait time.Duration) ([]DeviceInfo, error)
	Restore(req RestoreRequest, onProgress func(ProgressEvent)) error
	ExitRecovery(ecid uint64) error
	Doctor() DoctorReport
}

func DefaultLogDir() string {
	if runtime.GOOS == "windows" {
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			return filepath.Join(local, "irestore", "logs")
		}
	}
	if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
		return filepath.Join(cacheDir, "irestore", "logs")
	}
	return filepath.Join(os.TempDir(), "irestore", "logs")
}

func DefaultLogPath(serial string) string {
	sn := serial
	if sn == "" {
		sn = "unknown"
	}
	ts := time.Now().Format("20060102-150405")
	return filepath.Join(DefaultLogDir(), fmt.Sprintf("restore-%s-%s.log", sn, ts))
}

func PrintDoctor(rep DoctorReport) {
	if !rep.Supported {
		fmt.Printf("[INFO] Backend:          %s (%s)\n", rep.BackendName, rep.Platform)
		if rep.AMDSError != "" {
			fmt.Printf("[INFO] Status:           %s\n", rep.AMDSError)
		}
		printCachedIPSWs(rep.CachedIPSWs)
		return
	}

	if rep.AMDSError != "" {
		fmt.Printf("[FAIL] MobileDevice.dll: %s\n", rep.AMDSError)
	} else {
		fmt.Printf("[OK]   MobileDevice.dll: %s\n", rep.AMDSDir)
	}

	if rep.DriverOK {
		fmt.Printf("[OK]   USB driver:       %s\n", rep.DriverPath)
	} else {
		fmt.Printf("[FAIL] USB driver:       missing %s\n", rep.DriverPath)
	}

	if rep.AMDSPortOK {
		fmt.Printf("[OK]   AMDS usbmuxd:     127.0.0.1:27015 listening\n")
	} else {
		fmt.Printf("[WARN] AMDS usbmuxd:     127.0.0.1:27015 not listening (needed for RestoreOS phase)\n")
	}

	if rep.DevicesErr != "" {
		fmt.Printf("[FAIL] Devices:          %s\n", rep.DevicesErr)
	} else {
		fmt.Printf("[INFO] Devices found:    %d\n", len(rep.Devices))
		for _, d := range rep.Devices {
			fmt.Printf("       - SN=%s ECID=%s ChipID=%s BoardID=%s State=%s\n",
				d.SerialNumber, d.ECIDHex, d.ChipIDHex, d.BoardIDHex, d.StateName)
		}
	}

	printCachedIPSWs(rep.CachedIPSWs)
}

func printCachedIPSWs(items []ipsw.CachedIPSW) {
	fmt.Printf("[INFO] Cached IPSWs:     %d\n", len(items))
	for _, c := range items {
		if c.Error != "" {
			fmt.Printf("       - %s (error: %s)\n", c.Path, c.Error)
			continue
		}
		fmt.Printf("       - %s (iOS %s %s, types=%v)\n",
			c.Path, c.Manifest.ProductVersion, c.Manifest.ProductBuildVersion, c.Manifest.SupportedProductTypes)
	}
}

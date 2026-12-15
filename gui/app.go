package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/colemundus/irestore/internal/backend"
	"github.com/colemundus/irestore/internal/ipsw"
	"github.com/colemundus/irestore/internal/setup"
	"github.com/colemundus/irestore/internal/version"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx       context.Context
	restoreMu sync.Mutex
}

type VerifyResult struct {
	Path      string `json:"path"`
	Version   string `json:"version"`
	BuildID   string `json:"build_id"`
	SHA256    string `json:"sha256"`
	Signed    *bool  `json:"signed,omitempty"`
	MatchNote string `json:"match_note"`
}

type RestoreParams struct {
	ECIDHex       string `json:"ecid_hex"`
	SerialNumber  string `json:"serial_number"`
	ChipID        uint32 `json:"chip_id"`
	BoardID       uint32 `json:"board_id"`
	IPSWPath      string `json:"ipsw_path"`
	Mode          string `json:"mode"`
	Force         bool   `json:"force"`
	Verbose       bool   `json:"verbose"`
	KeepExtracted bool   `json:"keep_extracted"`
}

type RestoreResult struct {
	Success bool   `json:"success"`
	LogPath string `json:"log_path"`
	Message string `json:"message"`
}

type DownloadProgressPayload struct {
	Done  int64 `json:"done"`
	Total int64 `json:"total"`
	Pct   int   `json:"pct"`
}

type SetupProgressPayload struct {
	Step   string `json:"step"`
	Detail string `json:"detail"`
	Pct    int    `json:"pct"`
}

type RestoreProgressPayload struct {
	Phase           string `json:"phase"`
	Message         string `json:"message"`
	Status          string `json:"status"`
	Operation       int64  `json:"operation"`
	Progress        int64  `json:"progress"`
	OverallProgress int64  `json:"overall_progress"`
	DeviceState     string `json:"device_state"`
	ErrorText       string `json:"error_text,omitempty"`
	LogPath         string `json:"log_path,omitempty"`
}

func NewApp() *App {
	return &App{}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

func (a *App) emit(event string, data any) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, event, data)
	}
}

func (a *App) GetVersion() string {
	return version.String()
}

func (a *App) GetDoctor() backend.DoctorReport {
	return backend.Default("").Doctor()
}

func (a *App) ListDevices() ([]backend.DeviceInfo, error) {
	return backend.Default("").Discover(2 * time.Second)
}

func (a *App) ListCachedIPSWs() []ipsw.CachedIPSW {
	return ipsw.FindCached()
}

func (a *App) LookupHardwareModel(chipID uint32, boardID uint32) (*ipsw.DeviceModel, error) {
	return ipsw.LookupModelByHardware(chipID, boardID)
}

func (a *App) LookupSignedIPSWs(modelID string) ([]ipsw.FirmwareInfo, error) {
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return nil, fmt.Errorf("device model identifier is required")
	}
	return ipsw.FetchSigned(modelID)
}

func (a *App) InspectIPSW(path string) (*ipsw.Manifest, error) {
	return ipsw.Inspect(path)
}

func (a *App) BrowseIPSW() (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("window not ready")
	}
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Select IPSW Firmware File",
		Filters: []runtime.FileFilter{
			{DisplayName: "iOS Firmware (*.ipsw)", Pattern: "*.ipsw"},
			{DisplayName: "All Files (*.*)", Pattern: "*.*"},
		},
	})
}

func (a *App) DownloadIPSW(fw ipsw.FirmwareInfo) (string, error) {
	dirs := ipsw.DefaultCacheDirs()
	destDir := "."
	if len(dirs) > 0 {
		destDir = dirs[0]
	}
	path, err := ipsw.Download(fw, destDir, func(done, total int64) {
		pct := 0
		if total > 0 {
			pct = int((done * 100) / total)
		}
		a.emit("download:progress", DownloadProgressPayload{
			Done:  done,
			Total: total,
			Pct:   pct,
		})
	})
	if err != nil {
		return "", err
	}
	a.emit("download:progress", DownloadProgressPayload{
		Done:  fw.FileSize,
		Total: fw.FileSize,
		Pct:   100,
	})
	return path, nil
}

func (a *App) VerifyIPSW(path string) (VerifyResult, error) {
	m, err := ipsw.Inspect(path)
	if err != nil {
		return VerifyResult{}, err
	}
	var matched *ipsw.FirmwareInfo
	for _, pt := range m.SupportedProductTypes {
		fws, ferr := ipsw.FetchFirmwares(pt)
		if ferr != nil {
			continue
		}
		for i := range fws {
			if strings.EqualFold(fws[i].BuildID, m.ProductBuildVersion) {
				matched = &fws[i]
				break
			}
		}
		if matched != nil {
			break
		}
	}
	expected := ""
	if matched != nil {
		expected = matched.SHA256
	}
	actual, err := ipsw.VerifySHA256(path, expected, nil)
	if err != nil {
		return VerifyResult{
			Path:    path,
			Version: m.ProductVersion,
			BuildID: m.ProductBuildVersion,
			SHA256:  actual,
		}, err
	}
	res := VerifyResult{
		Path:      path,
		Version:   m.ProductVersion,
		BuildID:   m.ProductBuildVersion,
		SHA256:    actual,
		MatchNote: "Build not listed on ipsw.me; local file hash computed",
	}
	if matched != nil {
		signed := matched.Signed
		res.Signed = &signed
		if signed {
			res.MatchNote = "SHA-256 matched and Apple is signing this build"
		} else {
			res.MatchNote = "SHA-256 matched, but Apple is NO LONGER signing this build"
		}
	}
	return res, nil
}

func (a *App) ExitRecovery(ecidHex string) error {
	ecid, err := strconv.ParseUint(strings.TrimSpace(ecidHex), 0, 64)
	if err != nil {
		return fmt.Errorf("invalid ECID %q: %w", ecidHex, err)
	}
	return backend.Default("").ExitRecovery(ecid)
}

func (a *App) RunSetup(dryRun bool, amdsOnly bool, driverOnly bool) (setup.Result, error) {
	return setup.Run(setup.Options{
		DryRun:     dryRun,
		AMDSOnly:   amdsOnly,
		DriverOnly: driverOnly,
	}, func(step, detail string, pct int) {
		a.emit("setup:progress", SetupProgressPayload{
			Step:   step,
			Detail: detail,
			Pct:    pct,
		})
	})
}

func (a *App) OpenLogsDir() error {
	dir := backend.DefaultLogDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return openPathInShell(dir)
}

func (a *App) StartRestore(params RestoreParams) (RestoreResult, error) {
	if !a.restoreMu.TryLock() {
		return RestoreResult{}, fmt.Errorf("a restore is already running")
	}
	defer a.restoreMu.Unlock()

	ecid, err := strconv.ParseUint(strings.TrimSpace(params.ECIDHex), 0, 64)
	if err != nil {
		return RestoreResult{}, fmt.Errorf("invalid ECID %q: %w", params.ECIDHex, err)
	}

	mode := backend.RestoreModeErase
	if strings.EqualFold(params.Mode, string(backend.RestoreModeUpdate)) {
		mode = backend.RestoreModeUpdate
	}

	if params.IPSWPath == "" {
		return RestoreResult{}, fmt.Errorf("IPSW path is required")
	}
	st, err := os.Stat(params.IPSWPath)
	if err != nil {
		return RestoreResult{}, err
	}

	if !params.Force {
		m, err := ipsw.Inspect(params.IPSWPath)
		if err != nil {
			return RestoreResult{}, err
		}
		if _, err := ipsw.MatchIdentity(m, params.ChipID, params.BoardID, string(mode)); err != nil {
			return RestoreResult{}, err
		}
	}

	logPath := backend.DefaultLogPath(params.SerialNumber)
	bundleDir := params.IPSWPath
	if !st.IsDir() {
		bundleDir = filepath.Join(os.TempDir(), fmt.Sprintf("irestore-%s-%d", params.SerialNumber, time.Now().Unix()))
		a.emit("restore:progress", RestoreProgressPayload{
			Phase:   "extract",
			Message: fmt.Sprintf("Extracting %s...", filepath.Base(params.IPSWPath)),
			LogPath: logPath,
		})
		lastPct := -1
		if err := ipsw.Extract(params.IPSWPath, bundleDir, func(done, total int, _ string) {
			pct := (done * 100) / total
			if pct != lastPct {
				lastPct = pct
				a.emit("restore:progress", RestoreProgressPayload{
					Phase:    "extract",
					Message:  fmt.Sprintf("Extracting IPSW (%d/%d files)", done, total),
					Progress: int64(pct),
					LogPath:  logPath,
				})
			}
		}); err != nil {
			_ = os.RemoveAll(bundleDir)
			return RestoreResult{LogPath: logPath}, err
		}
		if !params.KeepExtracted {
			defer os.RemoveAll(bundleDir)
		}
	}

	a.emit("restore:progress", RestoreProgressPayload{
		Phase:   "restore",
		Message: fmt.Sprintf("Starting %s restore on SN=%s", mode, params.SerialNumber),
		LogPath: logPath,
	})

	err = backend.Default("").Restore(backend.RestoreRequest{
		ECID:      ecid,
		BundleDir: bundleDir,
		Mode:      mode,
		LogPath:   logPath,
		Verbose:   params.Verbose,
	}, func(ev backend.ProgressEvent) {
		stateName := ""
		if ev.DeviceState > 0 {
			stateName = backend.StateName(int32(ev.DeviceState))
		}
		a.emit("restore:progress", RestoreProgressPayload{
			Phase:           "restore",
			Message:         fmt.Sprintf("status=%s op=%d", ev.Status, ev.Operation),
			Status:          ev.Status,
			Operation:       ev.Operation,
			Progress:        ev.Progress,
			OverallProgress: ev.OverallProgress,
			DeviceState:     stateName,
			ErrorText:       ev.ErrorText,
			LogPath:         logPath,
		})
	})

	res := RestoreResult{
		Success: err == nil,
		LogPath: logPath,
	}
	if err != nil {
		res.Message = err.Error()
		a.emit("restore:done", res)
		return res, err
	}
	res.Message = "Restore succeeded"
	a.emit("restore:done", res)
	return res, nil
}

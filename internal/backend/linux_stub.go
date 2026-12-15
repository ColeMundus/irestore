//go:build !windows

package backend

import (
	"errors"
	"fmt"
	"runtime"
	"time"

	"github.com/colemundus/irestore/internal/ipsw"
)

var ErrUnsupportedOS = errors.New("Linux idevicerestore backend is planned for v1.1; ipsw subcommands work natively on Linux today")

type stubBackend struct{}

func Default(amdsDir string) Backend {
	return &stubBackend{}
}

func (b *stubBackend) Name() string {
	return "linux-stub"
}

func (b *stubBackend) Discover(wait time.Duration) ([]DeviceInfo, error) {
	return nil, ErrUnsupportedOS
}

func (b *stubBackend) Restore(req RestoreRequest, onProgress func(ProgressEvent)) error {
	return ErrUnsupportedOS
}

func (b *stubBackend) ExitRecovery(ecid uint64) error {
	return ErrUnsupportedOS
}

func (b *stubBackend) Doctor() DoctorReport {
	return DoctorReport{
		BackendName: b.Name(),
		Platform:    runtime.GOOS + "/" + runtime.GOARCH,
		Supported:   false,
		AMDSError:   ErrUnsupportedOS.Error(),
		DevicesErr:  ErrUnsupportedOS.Error(),
		CachedIPSWs: ipsw.FindCached(),
	}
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

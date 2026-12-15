//go:build !windows

package setup

import "fmt"

func Run(opts Options, onProgress ProgressFunc) (Result, error) {
	return Result{DryRun: opts.DryRun}, fmt.Errorf("prerequisite setup is only supported on Windows (Linux v1.1 will use system packages)")
}

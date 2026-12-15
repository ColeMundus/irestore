package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/colemundus/irestore/internal/backend"
	"github.com/colemundus/irestore/internal/ipsw"
	"github.com/colemundus/irestore/internal/setup"
	"github.com/colemundus/irestore/internal/version"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	sub := os.Args[1]
	args := os.Args[2:]
	switch sub {
	case "list":
		os.Exit(cmdList(args))
	case "doctor":
		os.Exit(cmdDoctor(args))
	case "setup":
		os.Exit(cmdSetup(args))
	case "ipsw":
		os.Exit(cmdIPSW(args))
	case "erase":
		os.Exit(cmdRestore(backend.RestoreModeErase, args))
	case "update":
		os.Exit(cmdRestore(backend.RestoreModeUpdate, args))
	case "exit-recovery":
		os.Exit(cmdExitRecovery(args))
	case "version", "-v", "--version":
		fmt.Println(version.String())
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", sub)
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Println(`irestore - iOS Recovery/DFU restore CLI and setup utility

Usage:
  irestore list [--wait 2s] [--json] [--amds-dir <dir>]
  irestore doctor [--json] [--amds-dir <dir>]
  irestore setup [--dry-run] [--amds-only] [--driver-only] [--json]
  irestore ipsw list [--json]
  irestore ipsw signed [--model <id>] [--json] [--amds-dir <dir>] [--wait 2s]
  irestore ipsw download [--model <id>] [--build <buildid>] [--out <dir>] [--amds-dir <dir>] [--wait 2s]
  irestore ipsw verify <path.ipsw>
  irestore erase --ipsw <path|auto|latest> [--ecid <hex>] [--serial <sn>] [--extract-dir <dir>] [--keep-extracted] [--log <file>] [--verbose] [--dry-run] [--yes|-y] [--force] [--amds-dir <dir>] [--wait 2s]
  irestore update --ipsw <path|auto|latest> [--ecid <hex>] [--serial <sn>] [--extract-dir <dir>] [--keep-extracted] [--log <file>] [--verbose] [--dry-run] [--yes|-y] [--force] [--amds-dir <dir>] [--wait 2s]
  irestore exit-recovery [--ecid <hex>] [--serial <sn>] [--amds-dir <dir>] [--wait 2s]
  irestore version`)
}

func printJSON(v any) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
	return 0
}

func cmdList(args []string) int {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	wait := fs.Duration("wait", 2*time.Second, "discovery wait")
	asJSON := fs.Bool("json", false, "json output")
	amdsDir := fs.String("amds-dir", "", "Mobile Device Support directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	devs, err := backend.Default(*amdsDir).Discover(*wait)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	if *asJSON {
		return printJSON(devs)
	}
	if len(devs) == 0 {
		fmt.Println("No connected iOS Recovery/DFU/Restorable devices found.")
		return 0
	}
	for _, d := range devs {
		fmt.Printf("SN=%-12s ECID=%s ChipID=%s BoardID=%s State=%s Loc=0x%X\n",
			d.SerialNumber, d.ECIDHex, d.ChipIDHex, d.BoardIDHex, d.StateName, d.LocationID)
	}
	return 0
}

func cmdDoctor(args []string) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "json output")
	amdsDir := fs.String("amds-dir", "", "Mobile Device Support directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	rep := backend.Default(*amdsDir).Doctor()
	if *asJSON {
		return printJSON(rep)
	}
	backend.PrintDoctor(rep)
	if !rep.Supported || rep.AMDSError != "" || !rep.DriverOK {
		return 1
	}
	return 0
}

func cmdSetup(args []string) int {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "resolve URLs and report planned steps without modifying system")
	amdsOnly := fs.Bool("amds-only", false, "install Apple Mobile Device Support only")
	driverOnly := fs.Bool("driver-only", false, "install Apple USB driver only")
	asJSON := fs.Bool("json", false, "json output")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	res, err := setup.Run(setup.Options{
		DryRun:     *dryRun,
		AMDSOnly:   *amdsOnly,
		DriverOnly: *driverOnly,
	}, func(step, detail string, pct int) {
		if !*asJSON {
			fmt.Printf("[%3d%%] %s: %s\n", pct, step, detail)
		}
	})
	if *asJSON {
		_ = printJSON(res)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			return 1
		}
		return 0
	}
	for _, s := range res.Steps {
		fmt.Printf("%-30s %-10s %s\n", s.Name, s.Status, s.Detail)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	return 0
}

func cmdIPSW(args []string) int {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: irestore ipsw <list|signed|download|verify> [flags]")
		return 2
	}
	switch args[0] {
	case "list":
		return cmdIPSWList(args[1:])
	case "signed":
		return cmdIPSWSigned(args[1:])
	case "download":
		return cmdIPSWDownload(args[1:])
	case "verify":
		return cmdIPSWVerify(args[1:])
	default:
		fmt.Fprintln(os.Stderr, "usage: irestore ipsw <list|signed|download|verify> [flags]")
		return 2
	}
}

func cmdIPSWList(args []string) int {
	fs := flag.NewFlagSet("ipsw list", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "json output")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	items := ipsw.FindCached()
	if *asJSON {
		return printJSON(items)
	}
	if len(items) == 0 {
		fmt.Println("No cached IPSW files found.")
		return 0
	}
	for _, item := range items {
		fmt.Printf("%s (%d MB)\n", item.Path, item.SizeBytes/(1024*1024))
		if item.Error != "" {
			fmt.Printf("  error: %s\n", item.Error)
			continue
		}
		fmt.Printf("  iOS %s (%s) types=%v\n",
			item.Manifest.ProductVersion, item.Manifest.ProductBuildVersion, item.Manifest.SupportedProductTypes)
		for _, id := range item.Manifest.Identities {
			if id.RestoreBehavior == "Erase" {
				fmt.Printf("  Erase identity: ChipID=%s BoardID=%s Class=%s Variant=%s\n",
					id.ChipIDHex, id.BoardIDHex, id.DeviceClass, id.Variant)
			}
		}
	}
	return 0
}

func resolveModelName(modelArg, amdsDir string, wait time.Duration) (string, string, error) {
	if modelArg != "" {
		return modelArg, "", nil
	}
	devs, err := backend.Default(amdsDir).Discover(wait)
	if err != nil {
		return "", "", err
	}
	if len(devs) == 0 {
		return "", "", fmt.Errorf("no connected device found; connect a device or pass --model (e.g. iPhone17,3)")
	}
	if len(devs) > 1 {
		return "", "", fmt.Errorf("multiple devices connected; pass --model explicitly")
	}
	m, err := ipsw.LookupModelByHardware(devs[0].ChipID, devs[0].BoardID)
	if err != nil {
		return "", "", err
	}
	return m.Identifier, m.Name, nil
}

func cmdIPSWSigned(args []string) int {
	fs := flag.NewFlagSet("ipsw signed", flag.ContinueOnError)
	model := fs.String("model", "", "device identifier (e.g. iPhone17,3)")
	asJSON := fs.Bool("json", false, "json output")
	amdsDir := fs.String("amds-dir", "", "Mobile Device Support directory")
	wait := fs.Duration("wait", 2*time.Second, "discovery wait")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	id, name, err := resolveModelName(*model, *amdsDir, *wait)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	fws, err := ipsw.FetchSigned(id)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	if *asJSON {
		return printJSON(fws)
	}
	if name != "" {
		fmt.Printf("Signed IPSWs for %s (%s):\n", id, name)
	} else {
		fmt.Printf("Signed IPSWs for %s:\n", id)
	}
	for _, fw := range fws {
		fmt.Printf("  iOS %-7s build=%-8s size=%5d MB  sha256=%s\n",
			fw.Version, fw.BuildID, fw.FileSize/(1024*1024), fw.SHA256)
	}
	return 0
}

func defaultDownloadDir() string {
	dirs := ipsw.DefaultCacheDirs()
	if len(dirs) > 0 {
		return dirs[0]
	}
	return "."
}

func downloadWithProgress(fw ipsw.FirmwareInfo, outDir string) (string, error) {
	fmt.Printf("Downloading iOS %s (%s) -> %s (%d MB)...\n",
		fw.Version, fw.BuildID, outDir, fw.FileSize/(1024*1024))
	lastPrint := time.Now()
	p, err := ipsw.Download(fw, outDir, func(done, total int64) {
		now := time.Now()
		if now.Sub(lastPrint) >= 2*time.Second || (total > 0 && done == total) {
			lastPrint = now
			if total > 0 {
				fmt.Printf("  download: %d / %d MB (%d%%)\n", done/(1024*1024), total/(1024*1024), (done*100)/total)
			} else {
				fmt.Printf("  download: %d MB\n", done/(1024*1024))
			}
		}
	})
	if err != nil {
		return "", err
	}
	fmt.Printf("Verified SHA-256: %s\n", p)
	return p, nil
}

func cmdIPSWDownload(args []string) int {
	fs := flag.NewFlagSet("ipsw download", flag.ContinueOnError)
	model := fs.String("model", "", "device identifier (e.g. iPhone17,3)")
	build := fs.String("build", "", "specific signed build ID (defaults to latest signed)")
	outDir := fs.String("out", defaultDownloadDir(), "destination directory")
	amdsDir := fs.String("amds-dir", "", "Mobile Device Support directory")
	wait := fs.Duration("wait", 2*time.Second, "discovery wait")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	id, _, err := resolveModelName(*model, *amdsDir, *wait)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	fws, err := ipsw.FetchSigned(id)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	if len(fws) == 0 {
		fmt.Fprintf(os.Stderr, "error: no signed IPSWs found for %s\n", id)
		return 1
	}
	chosen := fws[0]
	if *build != "" {
		found := false
		for _, fw := range fws {
			if strings.EqualFold(fw.BuildID, *build) {
				chosen = fw
				found = true
				break
			}
		}
		if !found {
			fmt.Fprintf(os.Stderr, "error: signed build %q not found for %s\n", *build, id)
			return 1
		}
	}
	if _, err := downloadWithProgress(chosen, *outDir); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	return 0
}

func cmdIPSWVerify(args []string) int {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: irestore ipsw verify <path.ipsw>")
		return 2
	}
	p := args[0]
	m, err := ipsw.Inspect(p)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	fmt.Printf("File:  %s\n", p)
	fmt.Printf("Build: iOS %s (%s) types=%v\n", m.ProductVersion, m.ProductBuildVersion, m.SupportedProductTypes)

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

	expectedSHA256 := ""
	if matched != nil {
		expectedSHA256 = matched.SHA256
	}
	actual, err := ipsw.VerifySHA256(p, expectedSHA256, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: %v\n", err)
		return 1
	}
	fmt.Printf("SHA256: %s\n", actual)
	if matched == nil {
		fmt.Println("Signing status: unknown (build not found on ipsw.me)")
		return 0
	}
	fmt.Printf("Signed by Apple: %v\n", matched.Signed)
	if !matched.Signed {
		return 1
	}
	return 0
}

func cmdExitRecovery(args []string) int {
	fs := flag.NewFlagSet("exit-recovery", flag.ContinueOnError)
	ecidArg := fs.String("ecid", "", "target ECID (hex or decimal)")
	serialArg := fs.String("serial", "", "target serial number")
	amdsDir := fs.String("amds-dir", "", "Mobile Device Support directory")
	wait := fs.Duration("wait", 2*time.Second, "discovery wait")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	b := backend.Default(*amdsDir)
	devs, err := b.Discover(*wait)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	dev, err := selectDevice(devs, *ecidArg, *serialArg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	if err := b.ExitRecovery(dev.ECID); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	fmt.Printf("Rebooted SN=%s (%s) with auto-boot enabled.\n", dev.SerialNumber, dev.ECIDHex)
	return 0
}

func cmdRestore(mode backend.RestoreMode, args []string) int {
	cmdName := strings.ToLower(string(mode))
	fs := flag.NewFlagSet(cmdName, flag.ContinueOnError)
	ipswArg := fs.String("ipsw", "auto", "path to .ipsw, extracted bundle dir, 'auto', or 'latest'")
	ecidArg := fs.String("ecid", "", "target ECID (hex or decimal)")
	serialArg := fs.String("serial", "", "target serial number")
	extractDir := fs.String("extract-dir", "", "directory to extract IPSW into")
	keepExtracted := fs.Bool("keep-extracted", false, "keep extracted IPSW directory after restore")
	logPath := fs.String("log", "", "restore log file path")
	verbose := fs.Bool("verbose", false, "verbose MobileDevice logging")
	dryRun := fs.Bool("dry-run", false, "verify device and IPSW match without modifying device")
	yes := fs.Bool("yes", false, "skip confirmation prompt")
	fs.BoolVar(yes, "y", false, "skip confirmation prompt")
	force := fs.Bool("force", false, "skip BuildManifest ChipID/BoardID validation")
	amdsDir := fs.String("amds-dir", "", "Mobile Device Support directory")
	wait := fs.Duration("wait", 2*time.Second, "discovery wait")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	b := backend.Default(*amdsDir)
	devs, err := b.Discover(*wait)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}

	dev, err := selectDevice(devs, *ecidArg, *serialArg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}

	if strings.EqualFold(*ipswArg, "latest") {
		model, err := ipsw.LookupModelByHardware(dev.ChipID, dev.BoardID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			return 1
		}
		fws, err := ipsw.FetchSigned(model.Identifier)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			return 1
		}
		if len(fws) == 0 {
			fmt.Fprintf(os.Stderr, "error: no signed IPSWs found for %s\n", model.Identifier)
			return 1
		}
		fw := fws[0]
		if *dryRun {
			fmt.Printf("DRY-RUN: ready to %s-restore (latest signed)\n", cmdName)
			fmt.Printf("  Device:   SN=%s ECID=%s ChipID=%s BoardID=%s State=%s (%s %s)\n",
				dev.SerialNumber, dev.ECIDHex, dev.ChipIDHex, dev.BoardIDHex, dev.StateName, model.Identifier, model.Name)
			fmt.Printf("  Signed:   iOS %s (%s) size=%d MB sha256=%s\n",
				fw.Version, fw.BuildID, fw.FileSize/(1024*1024), fw.SHA256)
			fmt.Printf("  URL:      %s\n", fw.URL)
			fmt.Printf("  Options:  RestoreBehavior=%s AuthInstallRestoreBehavior=%s\n", mode, mode)
			return 0
		}
		dlPath, err := downloadWithProgress(fw, defaultDownloadDir())
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			return 1
		}
		*ipswArg = dlPath
	}

	resolvedIPSW, manifest, matchedID, err := resolveIPSW(*ipswArg, dev, string(mode), *force)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}

	st, err := os.Stat(resolvedIPSW)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	bundleDir := resolvedIPSW
	tempCreated := false
	if !st.IsDir() {
		if *extractDir != "" {
			bundleDir = *extractDir
		} else {
			bundleDir = filepath.Join(os.TempDir(), fmt.Sprintf("irestore-%s-%d", dev.SerialNumber, time.Now().Unix()))
			tempCreated = true
		}
	}

	if *dryRun {
		fmt.Printf("DRY-RUN: ready to %s-restore\n", cmdName)
		fmt.Printf("  Device:   SN=%s ECID=%s ChipID=%s BoardID=%s State=%s\n",
			dev.SerialNumber, dev.ECIDHex, dev.ChipIDHex, dev.BoardIDHex, dev.StateName)
		fmt.Printf("  IPSW:     %s\n", resolvedIPSW)
		if manifest != nil {
			fmt.Printf("  OS Build: iOS %s (%s)\n", manifest.ProductVersion, manifest.ProductBuildVersion)
		}
		if matchedID != nil {
			fmt.Printf("  Identity: %s (Class=%s ChipID=%s BoardID=%s)\n",
				matchedID.Variant, matchedID.DeviceClass, matchedID.ChipIDHex, matchedID.BoardIDHex)
		}
		fmt.Printf("  Bundle:   %s\n", bundleDir)
		fmt.Printf("  Options:  RestoreBehavior=%s AuthInstallRestoreBehavior=%s\n", mode, mode)
		return 0
	}

	if !*yes {
		token := strings.ToUpper(string(mode))
		if mode == backend.RestoreModeErase {
			fmt.Printf("ERASE WARNING: This will wipe SN=%s (%s) with %s.\nType %s to continue: ",
				dev.SerialNumber, dev.ECIDHex, filepath.Base(resolvedIPSW), token)
		} else {
			fmt.Printf("UPDATE WARNING: This will update SN=%s (%s) with %s.\nType %s to continue: ",
				dev.SerialNumber, dev.ECIDHex, filepath.Base(resolvedIPSW), token)
		}
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if strings.TrimSpace(line) != token {
			fmt.Println("Aborted.")
			return 1
		}
	}

	if !st.IsDir() {
		fmt.Printf("Extracting %s -> %s ...\n", resolvedIPSW, bundleDir)
		lastPct := -1
		if err := ipsw.Extract(resolvedIPSW, bundleDir, func(done, total int, _ string) {
			pct := (done * 100) / total
			if pct != lastPct && pct%10 == 0 {
				lastPct = pct
				fmt.Printf("  extract: %d%% (%d/%d)\n", pct, done, total)
			}
		}); err != nil {
			fmt.Fprintf(os.Stderr, "extract failed: %v\n", err)
			return 1
		}
		if tempCreated && !*keepExtracted {
			defer os.RemoveAll(bundleDir)
		}
	}

	logFile := *logPath
	if logFile == "" {
		logFile = backend.DefaultLogPath(dev.SerialNumber)
	}
	fmt.Printf("Starting %s restore on SN=%s (%s); log=%s\n", cmdName, dev.SerialNumber, dev.ECIDHex, logFile)

	lastLine := ""
	err = b.Restore(backend.RestoreRequest{
		ECID:      dev.ECID,
		BundleDir: bundleDir,
		Mode:      mode,
		LogPath:   logFile,
		Verbose:   *verbose,
	}, func(ev backend.ProgressEvent) {
		line := fmt.Sprintf("status=%s op=%d progress=%d%%", ev.Status, ev.Operation, ev.Progress)
		if ev.OverallProgress >= 0 {
			line += fmt.Sprintf(" overall=%d%%", ev.OverallProgress)
		}
		if ev.DeviceState > 0 {
			line += fmt.Sprintf(" state=%s", backend.StateName(int32(ev.DeviceState)))
		}
		if ev.ErrorText != "" {
			line += " error=" + ev.ErrorText
		}
		if line != lastLine {
			lastLine = line
			fmt.Println(" ", line)
		}
		if *verbose && ev.Raw != "" {
			fmt.Println("  raw:", ev.Raw)
		}
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "restore failed: %v (see %s)\n", err, logFile)
		return 1
	}
	fmt.Println("Restore succeeded.")
	return 0
}

func selectDevice(devs []backend.DeviceInfo, ecidArg, serialArg string) (backend.DeviceInfo, error) {
	if len(devs) == 0 {
		return backend.DeviceInfo{}, fmt.Errorf("no connected iOS devices found")
	}
	var wantECID uint64
	var hasECID bool
	if ecidArg != "" {
		v, err := strconv.ParseUint(strings.TrimSpace(ecidArg), 0, 64)
		if err != nil {
			return backend.DeviceInfo{}, fmt.Errorf("invalid --ecid %q: %w", ecidArg, err)
		}
		wantECID = v
		hasECID = true
	}

	var matched []backend.DeviceInfo
	for _, d := range devs {
		if hasECID && d.ECID != wantECID {
			continue
		}
		if serialArg != "" && !strings.EqualFold(d.SerialNumber, serialArg) {
			continue
		}
		matched = append(matched, d)
	}
	if len(matched) == 0 {
		return backend.DeviceInfo{}, fmt.Errorf("no connected device matched filter")
	}
	if len(matched) > 1 {
		return backend.DeviceInfo{}, fmt.Errorf("multiple devices matched (%d); pass --ecid or --serial", len(matched))
	}
	return matched[0], nil
}

func resolveIPSW(arg string, dev backend.DeviceInfo, behavior string, force bool) (string, *ipsw.Manifest, *ipsw.BuildIdentity, error) {
	if arg == "" || strings.EqualFold(arg, "auto") {
		cached := ipsw.FindCached()
		var matches []ipsw.CachedIPSW
		var matchedID *ipsw.BuildIdentity
		for _, c := range cached {
			if c.Error != "" || c.Manifest == nil {
				continue
			}
			id, err := ipsw.MatchIdentity(c.Manifest, dev.ChipID, dev.BoardID, behavior)
			if err == nil {
				matches = append(matches, c)
				matchedID = id
			}
		}
		if len(matches) == 0 {
			return "", nil, nil, fmt.Errorf("no cached IPSW matches ChipID=%s BoardID=%s", dev.ChipIDHex, dev.BoardIDHex)
		}
		if len(matches) > 1 {
			return "", nil, nil, fmt.Errorf("multiple cached IPSWs match ChipID=%s BoardID=%s; pass --ipsw explicitly", dev.ChipIDHex, dev.BoardIDHex)
		}
		return matches[0].Path, matches[0].Manifest, matchedID, nil
	}

	m, err := ipsw.Inspect(arg)
	if err != nil {
		if force {
			return arg, nil, nil, nil
		}
		return "", nil, nil, err
	}
	id, err := ipsw.MatchIdentity(m, dev.ChipID, dev.BoardID, behavior)
	if err != nil && !force {
		return "", nil, nil, err
	}
	return arg, m, id, nil
}

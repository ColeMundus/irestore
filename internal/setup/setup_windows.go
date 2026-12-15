//go:build windows

package setup

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/colemundus/irestore/internal/backend"
	"github.com/colemundus/irestore/internal/version"
)

type authenticodeInfo struct {
	Status int `json:"Status"`
	Subject string `json:"Subject"`
}

func httpClient() *http.Client {
	return &http.Client{Timeout: 5 * time.Minute}
}

func resolveITunesURL() (string, error) {
	client := &http.Client{
		Timeout: 20 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequest(http.MethodHead, ITunesWin64URL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "irestore/"+version.Version)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	if loc := resp.Header.Get("Location"); loc != "" {
		return loc, nil
	}
	return ITunesWin64URL, nil
}

func resolveDriverCABURL() (string, string, error) {
	client := &http.Client{Timeout: 25 * time.Second}
	req, err := http.NewRequest(http.MethodGet, CatalogSearchURL, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		return "", "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("Microsoft Update Catalog returned HTTP %d", resp.StatusCode)
	}
	entries := ParseCatalogSearchHTML(string(body))
	if len(entries) == 0 {
		return "", "", fmt.Errorf("no Apple Mobile Device USB driver package found on Microsoft Update Catalog")
	}

	chosen := entries[0]
	payload := fmt.Sprintf(`[{"size":0,"languages":"","uidInfo":"%s","updateID":"%s"}]`, chosen.GUID, chosen.GUID)
	form := url.Values{}
	form.Set("updateIDs", payload)

	postReq, err := http.NewRequest(http.MethodPost, CatalogDownloadURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", err
	}
	postReq.Header.Set("User-Agent", "Mozilla/5.0")
	postReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	postResp, err := client.Do(postReq)
	if err != nil {
		return "", "", err
	}
	dlBody, err := io.ReadAll(postResp.Body)
	postResp.Body.Close()
	if err != nil {
		return "", "", err
	}
	urls := ParseCatalogDownloadHTML(string(dlBody))
	if len(urls) == 0 {
		return "", "", fmt.Errorf("no .cab download URL returned for %s (%s)", chosen.Title, chosen.GUID)
	}
	return urls[0], chosen.Title, nil
}

func Run(opts Options, onProgress ProgressFunc) (Result, error) {
	if opts.AMDSOnly && opts.DriverOnly {
		return Result{}, fmt.Errorf("cannot combine --amds-only and --driver-only")
	}

	rep := backend.Default("").Doctor()
	amdsNeeded := rep.AMDSError != ""
	driverNeeded := !rep.DriverOK
	if opts.AMDSOnly {
		driverNeeded = false
	}
	if opts.DriverOnly {
		amdsNeeded = false
	}

	res := Result{
		DryRun:       opts.DryRun,
		AMDSNeeded:   amdsNeeded,
		DriverNeeded: driverNeeded,
	}

	if amdsNeeded || opts.DryRun {
		if onProgress != nil {
			onProgress("resolve", "Resolving official Apple installer URL", 5)
		}
		if u, err := resolveITunesURL(); err == nil {
			res.AMDSURL = u
		} else if amdsNeeded {
			return res, fmt.Errorf("failed to resolve Apple installer URL: %w", err)
		} else {
			res.AMDSURL = ITunesWin64URL
		}
	}

	var driverTitle string
	if driverNeeded || opts.DryRun {
		if onProgress != nil {
			onProgress("resolve", "Querying Microsoft Update Catalog for Apple USB driver", 10)
		}
		if u, title, err := resolveDriverCABURL(); err == nil {
			res.DriverURL = u
			driverTitle = title
		} else if driverNeeded {
			return res, fmt.Errorf("failed to resolve Apple USB driver URL: %w", err)
		}
	}

	if opts.DryRun {
		if amdsNeeded {
			res.Steps = append(res.Steps, StepResult{
				Name:   "Apple Mobile Device Support",
				Status: "planned",
				Detail: "Would download iTunes64Setup.exe, verify Apple Inc. signature, extract and install ONLY AppleMobileDeviceSupport64.msi from " + res.AMDSURL,
			})
		} else {
			res.Steps = append(res.Steps, StepResult{
				Name:   "Apple Mobile Device Support",
				Status: "present",
				Detail: rep.AMDSDir,
			})
		}
		if driverNeeded {
			res.Steps = append(res.Steps, StepResult{
				Name:   "Apple USB Driver",
				Status: "planned",
				Detail: fmt.Sprintf("Would download and verify %s (%s) and install via pnputil", driverTitle, res.DriverURL),
			})
		} else {
			res.Steps = append(res.Steps, StepResult{
				Name:   "Apple USB Driver",
				Status: "present",
				Detail: rep.DriverPath,
			})
		}
		return res, nil
	}

	if !amdsNeeded && !driverNeeded {
		res.Steps = append(res.Steps,
			StepResult{Name: "Apple Mobile Device Support", Status: "present", Detail: rep.AMDSDir},
			StepResult{Name: "Apple USB Driver", Status: "present", Detail: rep.DriverPath},
		)
		if onProgress != nil {
			onProgress("done", "All Windows prerequisites already installed", 100)
		}
		return res, nil
	}

	tmpDir, err := os.MkdirTemp("", "irestore-setup-*")
	if err != nil {
		return res, err
	}
	defer os.RemoveAll(tmpDir)

	if amdsNeeded {
		if err := installAMDS(tmpDir, res.AMDSURL, onProgress); err != nil {
			res.Steps = append(res.Steps, StepResult{Name: "Apple Mobile Device Support", Status: "failed", Detail: err.Error()})
			return res, err
		}
		res.Steps = append(res.Steps, StepResult{Name: "Apple Mobile Device Support", Status: "installed", Detail: "Installed AppleMobileDeviceSupport64.msi"})
	} else if !opts.DriverOnly {
		res.Steps = append(res.Steps, StepResult{Name: "Apple Mobile Device Support", Status: "present", Detail: rep.AMDSDir})
	}

	if driverNeeded {
		if err := installDriver(tmpDir, res.DriverURL, onProgress); err != nil {
			res.Steps = append(res.Steps, StepResult{Name: "Apple USB Driver", Status: "failed", Detail: err.Error()})
			return res, err
		}
		res.Steps = append(res.Steps, StepResult{Name: "Apple USB Driver", Status: "installed", Detail: driverTitle})
	} else if !opts.AMDSOnly {
		res.Steps = append(res.Steps, StepResult{Name: "Apple USB Driver", Status: "present", Detail: rep.DriverPath})
	}

	if onProgress != nil {
		onProgress("done", "Setup complete", 100)
	}
	return res, nil
}

func installAMDS(tmpDir, exeURL string, onProgress ProgressFunc) error {
	exePath := filepath.Join(tmpDir, "iTunes64Setup.exe")
	if onProgress != nil {
		onProgress("download-amds", "Downloading official iTunes64Setup.exe from Apple", 15)
	}
	if err := downloadFile(exeURL, exePath, func(done, total int64) {
		if onProgress != nil && total > 0 {
			pct := 15 + int((done*35)/total)
			onProgress("download-amds", fmt.Sprintf("Downloading Apple installer (%d/%d MB)", done/(1024*1024), total/(1024*1024)), pct)
		}
	}); err != nil {
		return err
	}

	if onProgress != nil {
		onProgress("verify-amds", "Verifying Apple Authenticode signature on installer", 52)
	}
	if err := verifyAuthenticode(exePath, []string{"CN=Apple Inc."}); err != nil {
		return err
	}

	f, err := os.Open(exePath)
	if err != nil {
		return err
	}
	offset, size, err := FindEmbeddedCAB(f)
	if err != nil {
		f.Close()
		return err
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		f.Close()
		return err
	}
	cabPath := filepath.Join(tmpDir, "itunes.cab")
	cabOut, err := os.Create(cabPath)
	if err != nil {
		f.Close()
		return err
	}
	_, copyErr := io.CopyN(cabOut, f, int64(size))
	closeErr := cabOut.Close()
	f.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}

	extractDir := filepath.Join(tmpDir, "msi")
	if err := os.MkdirAll(extractDir, 0o755); err != nil {
		return err
	}
	if onProgress != nil {
		onProgress("extract-amds", "Extracting AppleMobileDeviceSupport64.msi only", 58)
	}
	expCmd := exec.Command("expand.exe", "-F:AppleMobileDeviceSupport64.msi", cabPath, extractDir)
	if out, err := expCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("expand AppleMobileDeviceSupport64.msi failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}

	msiPath := filepath.Join(extractDir, "AppleMobileDeviceSupport64.msi")
	if _, err := os.Stat(msiPath); err != nil {
		return fmt.Errorf("AppleMobileDeviceSupport64.msi missing after extract: %w", err)
	}

	if err := verifyAuthenticode(msiPath, []string{"CN=Apple Inc."}); err != nil {
		return err
	}

	if onProgress != nil {
		onProgress("install-amds", "Installing Apple Mobile Device Support (UAC prompt may appear)", 65)
	}
	psArgList := fmt.Sprintf(`/i "%s" /qn /norestart`, msiPath)
	if code, err := runElevatedWait("msiexec.exe", psArgList); err != nil {
		return err
	} else if code != 0 && code != 3010 {
		return fmt.Errorf("msiexec failed with exit code %d", code)
	}

	rep := backend.Default("").Doctor()
	if rep.AMDSError != "" {
		return fmt.Errorf("Apple Mobile Device Support still unavailable after install: %s", rep.AMDSError)
	}
	return nil
}

func installDriver(tmpDir, cabURL string, onProgress ProgressFunc) error {
	cabPath := filepath.Join(tmpDir, "apple-usb-driver.cab")
	if onProgress != nil {
		onProgress("download-driver", "Downloading Apple USB driver from Microsoft Update Catalog", 75)
	}
	if err := downloadFile(cabURL, cabPath, nil); err != nil {
		return err
	}

	if err := verifyAuthenticode(cabPath, []string{
		"CN=Microsoft Windows Hardware Compatibility Publisher",
		"CN=Apple Inc.",
		"CN=Microsoft Corporation",
	}); err != nil {
		return err
	}

	drvDir := filepath.Join(tmpDir, "driver")
	if err := os.MkdirAll(drvDir, 0o755); err != nil {
		return err
	}
	expCmd := exec.Command("expand.exe", "-F:*", cabPath, drvDir)
	if out, err := expCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("expand driver cab failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}

	infs, err := filepath.Glob(filepath.Join(drvDir, "*.inf"))
	if err != nil || len(infs) == 0 {
		return fmt.Errorf("no .inf driver file found inside driver archive")
	}

	if onProgress != nil {
		onProgress("install-driver", "Installing Apple USB driver via pnputil (UAC prompt may appear)", 88)
	}
	for _, inf := range infs {
		argList := fmt.Sprintf(`/add-driver "%s" /install`, inf)
		if code, err := runElevatedWait("pnputil.exe", argList); err != nil {
			return err
		} else if code != 0 && code != 3010 && code != 259 {
			return fmt.Errorf("pnputil failed on %s with exit code %d", filepath.Base(inf), code)
		}
	}

	rep := backend.Default("").Doctor()
	if !rep.DriverOK {
		return fmt.Errorf("driver install finished, but expected driver files were not detected; a device plug-in or reboot may be required")
	}
	return nil
}

func downloadFile(srcURL, destPath string, onProgress func(done, total int64)) error {
	req, err := http.NewRequest(http.MethodGet, srcURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "irestore/"+version.Version)

	resp, err := httpClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d downloading %s", resp.StatusCode, srcURL)
	}

	out, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer out.Close()

	buf := make([]byte, 512*1024)
	var done int64
	var lastReport int64
	total := resp.ContentLength
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				return werr
			}
			done += int64(n)
			if onProgress != nil && (done-lastReport >= 4*1024*1024 || (total > 0 && done == total)) {
				lastReport = done
				onProgress(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	return out.Close()
}

func verifyAuthenticode(filePath string, allowedSubjects []string) error {
	escaped := strings.ReplaceAll(filePath, `'`, `''`)
	script := fmt.Sprintf(`$s = Get-AuthenticodeSignature -LiteralPath '%s'; [pscustomobject]@{ Status = [int]$s.Status; Subject = if ($s.SignerCertificate) { $s.SignerCertificate.Subject } else { '' } } | ConvertTo-Json -Compress`, escaped)
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-InputFormat", "None", "-Command", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("Get-AuthenticodeSignature failed for %s: %w (%s)", filepath.Base(filePath), err, strings.TrimSpace(string(out)))
	}
	var info authenticodeInfo
	if err := json.Unmarshal(out, &info); err != nil {
		return fmt.Errorf("failed to parse Authenticode output for %s: %w (%s)", filepath.Base(filePath), err, strings.TrimSpace(string(out)))
	}
	if info.Status != 0 {
		return fmt.Errorf("Authenticode signature invalid for %s (status=%d subject=%q)", filepath.Base(filePath), info.Status, info.Subject)
	}
	if !IsTrustedSubject(info.Subject, allowedSubjects) {
		return fmt.Errorf("untrusted Authenticode signer for %s: %q", filepath.Base(filePath), info.Subject)
	}
	return nil
}

func runElevatedWait(exe, argList string) (int, error) {
	escExe := strings.ReplaceAll(exe, `'`, `''`)
	escArgs := strings.ReplaceAll(argList, `'`, `''`)
	script := fmt.Sprintf(`$p = Start-Process -FilePath '%s' -ArgumentList '%s' -Verb RunAs -Wait -PassThru -WindowStyle Hidden; [Console]::Out.Write($p.ExitCode)`, escExe, escArgs)
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-InputFormat", "None", "-Command", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return -1, fmt.Errorf("elevated %s failed: %w (%s)", exe, err, strings.TrimSpace(string(out)))
	}
	var code int
	if _, serr := fmt.Sscanf(strings.TrimSpace(string(out)), "%d", &code); serr != nil {
		return -1, fmt.Errorf("unexpected exit code output from %s: %q", exe, strings.TrimSpace(string(out)))
	}
	return code, nil
}

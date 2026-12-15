package setup

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

const (
	ITunesWin64URL     = "https://www.apple.com/itunes/download/win64"
	CatalogSearchURL   = "https://www.catalog.update.microsoft.com/Search.aspx?q=Apple+Mobile+Device+USB"
	CatalogDownloadURL = "https://www.catalog.update.microsoft.com/DownloadDialog.aspx"
)

type Options struct {
	DryRun     bool `json:"dry_run"`
	AMDSOnly   bool `json:"amds_only"`
	DriverOnly bool `json:"driver_only"`
}

type CatalogEntry struct {
	GUID  string `json:"guid"`
	Title string `json:"title"`
}

type StepResult struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type Result struct {
	DryRun       bool         `json:"dry_run"`
	AMDSNeeded   bool         `json:"amds_needed"`
	DriverNeeded bool         `json:"driver_needed"`
	AMDSURL      string       `json:"amds_url,omitempty"`
	DriverURL    string       `json:"driver_url,omitempty"`
	Steps        []StepResult `json:"steps"`
}

type ProgressFunc func(step, detail string, pct int)

var (
	catalogRowRe = regexp.MustCompile(`(?is)goToDetails\(['"]([0-9a-f-]+)['"]\)[^>]*>([\s\S]*?)</a>`)
	catalogCabRe = regexp.MustCompile(`https://[^\s'"]*download\.windowsupdate\.com/[^\s'"]*\.cab`)
)

func FindEmbeddedCAB(r io.ReadSeeker) (int64, uint32, error) {
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return 0, 0, err
	}

	const chunkSize = 1024 * 1024
	const headerLen = 36
	sig := []byte("MSCF")

	buf := make([]byte, chunkSize+headerLen)
	carry := 0
	var fileOffset int64

	for {
		n, err := r.Read(buf[carry : carry+chunkSize])
		total := carry + n
		if total >= headerLen {
			searchLimit := total - headerLen + 1
			pos := 0
			for pos < searchLimit {
				idx := bytes.Index(buf[pos:searchLimit], sig)
				if idx < 0 {
					break
				}
				candidatePos := pos + idx
				hdr := buf[candidatePos : candidatePos+headerLen]
				if size, ok := validateCABHeader(hdr); ok {
					return fileOffset - int64(carry) + int64(candidatePos), size, nil
				}
				pos = candidatePos + 4
			}
			keep := headerLen - 1
			copy(buf[:keep], buf[total-keep:total])
			carry = keep
		} else {
			carry = total
		}
		fileOffset += int64(n)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return 0, 0, err
		}
	}

	return 0, 0, fmt.Errorf("embedded MSCF CAB header not found")
}

func validateCABHeader(hdr []byte) (uint32, bool) {
	if len(hdr) < 36 || string(hdr[0:4]) != "MSCF" {
		return 0, false
	}
	res1 := binary.LittleEndian.Uint32(hdr[4:8])
	cbCab := binary.LittleEndian.Uint32(hdr[8:12])
	res2 := binary.LittleEndian.Uint32(hdr[12:16])
	coffFiles := binary.LittleEndian.Uint32(hdr[16:20])
	res3 := binary.LittleEndian.Uint32(hdr[20:24])
	verMinor := hdr[24]
	verMajor := hdr[25]
	cFolders := binary.LittleEndian.Uint16(hdr[26:28])
	cFiles := binary.LittleEndian.Uint16(hdr[28:30])

	if res1 != 0 || res2 != 0 || res3 != 0 {
		return 0, false
	}
	if verMinor != 3 || verMajor != 1 {
		return 0, false
	}
	if cbCab <= 64 || coffFiles < 36 || coffFiles >= cbCab {
		return 0, false
	}
	if cFolders < 1 || cFiles < 1 {
		return 0, false
	}
	return cbCab, true
}

func ParseCatalogSearchHTML(html string) []CatalogEntry {
	matches := catalogRowRe.FindAllStringSubmatch(html, -1)
	var out []CatalogEntry
	for _, m := range matches {
		if len(m) < 3 {
			continue
		}
		guid := strings.TrimSpace(m[1])
		title := strings.Join(strings.Fields(m[2]), " ")
		lower := strings.ToLower(title)
		if !strings.Contains(lower, "apple") {
			continue
		}
		if !strings.Contains(lower, "usbdevice") && !strings.Contains(lower, "apple mobile device usb") {
			continue
		}
		out = append(out, CatalogEntry{GUID: guid, Title: title})
	}
	return out
}

func ParseCatalogDownloadHTML(html string) []string {
	raw := catalogCabRe.FindAllString(html, -1)
	seen := make(map[string]struct{}, len(raw))
	var out []string
	for _, u := range raw {
		if _, ok := seen[u]; ok {
			continue
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	return out
}

func IsTrustedSubject(subject string, allowedSubstrings []string) bool {
	if strings.TrimSpace(subject) == "" {
		return false
	}
	lower := strings.ToLower(subject)
	for _, allow := range allowedSubstrings {
		if allow != "" && strings.Contains(lower, strings.ToLower(allow)) {
			return true
		}
	}
	return false
}

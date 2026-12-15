package ipsw

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/colemundus/irestore/internal/version"
)

var APIBase = "https://api.ipsw.me/v4"

var HTTPClient = &http.Client{
	Timeout: 0,
}

type DeviceBoard struct {
	BoardConfig string `json:"boardconfig"`
	Platform    string `json:"platform"`
	CPID        uint32 `json:"cpid"`
	BDID        uint32 `json:"bdid"`
}

type DeviceModel struct {
	Name        string        `json:"name"`
	Identifier  string        `json:"identifier"`
	BoardConfig string        `json:"boardconfig"`
	Platform    string        `json:"platform"`
	CPID        uint32        `json:"cpid"`
	BDID        uint32        `json:"bdid"`
	Boards      []DeviceBoard `json:"boards"`
}

type FirmwareInfo struct {
	Identifier  string `json:"identifier"`
	Version     string `json:"version"`
	BuildID     string `json:"buildid"`
	URL         string `json:"url"`
	FileSize    int64  `json:"filesize"`
	SHA1        string `json:"sha1sum"`
	SHA256      string `json:"sha256sum"`
	Signed      bool   `json:"signed"`
	ReleaseDate string `json:"releasedate"`
}

type deviceResponse struct {
	Identifier string         `json:"identifier"`
	Name       string         `json:"name"`
	Firmwares  []FirmwareInfo `json:"firmwares"`
}

func fetchJSON(endpoint string, out any) error {
	client := &http.Client{Timeout: 30 * time.Second}
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "irestore/"+version.Version)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d from %s", resp.StatusCode, endpoint)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func LookupModelByHardware(chipID, boardID uint32) (*DeviceModel, error) {
	var models []DeviceModel
	if err := fetchJSON(strings.TrimRight(APIBase, "/")+"/devices", &models); err != nil {
		return nil, err
	}
	for i := range models {
		m := &models[i]
		if m.CPID == chipID && m.BDID == boardID {
			return m, nil
		}
		for _, b := range m.Boards {
			if b.CPID == chipID && b.BDID == boardID {
				return m, nil
			}
		}
	}
	return nil, fmt.Errorf("no device model found for ChipID=0x%X BoardID=0x%X", chipID, boardID)
}

func FetchFirmwares(identifier string) ([]FirmwareInfo, error) {
	var resp deviceResponse
	u := fmt.Sprintf("%s/device/%s?type=ipsw", strings.TrimRight(APIBase, "/"), url.PathEscape(identifier))
	if err := fetchJSON(u, &resp); err != nil {
		return nil, err
	}
	for i := range resp.Firmwares {
		if resp.Firmwares[i].Identifier == "" {
			resp.Firmwares[i].Identifier = resp.Identifier
		}
	}
	return resp.Firmwares, nil
}

func FetchSigned(identifier string) ([]FirmwareInfo, error) {
	all, err := FetchFirmwares(identifier)
	if err != nil {
		return nil, err
	}
	var out []FirmwareInfo
	for _, fw := range all {
		if fw.Signed {
			out = append(out, fw)
		}
	}
	return out, nil
}

func VerifySHA256(filePath, expected string, onProgress func(done, total int64)) (string, error) {
	return verifyFileHash(filePath, expected, sha256.New(), onProgress)
}

func VerifySHA1(filePath, expected string, onProgress func(done, total int64)) (string, error) {
	return verifyFileHash(filePath, expected, sha1.New(), onProgress)
}

func verifyFileHash(filePath, expected string, h hash.Hash, onProgress func(done, total int64)) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	var total int64
	if st, err := f.Stat(); err == nil {
		total = st.Size()
	}

	buf := make([]byte, 1024*1024)
	var done int64
	var lastReported int64
	for {
		n, rerr := f.Read(buf)
		if n > 0 {
			_, _ = h.Write(buf[:n])
			done += int64(n)
			if onProgress != nil && (done-lastReported >= 32*1024*1024 || done == total) {
				lastReported = done
				onProgress(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", rerr
		}
	}

	actual := hex.EncodeToString(h.Sum(nil))
	if expected != "" && !strings.EqualFold(actual, strings.TrimSpace(expected)) {
		return actual, fmt.Errorf("checksum mismatch for %s: got %s, expected %s", filepath.Base(filePath), actual, expected)
	}
	return actual, nil
}

func filenameForFirmware(fw FirmwareInfo) string {
	if fw.URL != "" {
		if u, err := url.Parse(fw.URL); err == nil {
			base := path.Base(u.Path)
			if base != "" && base != "." && base != "/" {
				return base
			}
		}
	}
	return fmt.Sprintf("%s_%s_%s_Restore.ipsw", fw.Identifier, fw.Version, fw.BuildID)
}

func verifyFirmwareFile(filePath string, fw FirmwareInfo, onProgress func(done, total int64)) error {
	if fw.SHA256 != "" {
		_, err := VerifySHA256(filePath, fw.SHA256, onProgress)
		return err
	}
	if fw.SHA1 != "" {
		_, err := VerifySHA1(filePath, fw.SHA1, onProgress)
		return err
	}
	return nil
}

func Download(fw FirmwareInfo, destDir string, onProgress func(done, total int64)) (string, error) {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}
	filename := filenameForFirmware(fw)
	destPath := filepath.Join(destDir, filename)

	if st, err := os.Stat(destPath); err == nil {
		if fw.FileSize == 0 || st.Size() == fw.FileSize {
			if err := verifyFirmwareFile(destPath, fw, nil); err == nil {
				return destPath, nil
			}
		}
	}

	partPath := destPath + ".part"
	var offset int64
	if st, err := os.Stat(partPath); err == nil {
		if fw.FileSize > 0 && st.Size() > 0 && st.Size() < fw.FileSize {
			offset = st.Size()
		} else if st.Size() == fw.FileSize && fw.FileSize > 0 {
			if err := verifyFirmwareFile(partPath, fw, nil); err == nil {
				_ = os.Remove(destPath)
				if rerr := os.Rename(partPath, destPath); rerr != nil {
					return "", rerr
				}
				return destPath, nil
			}
			_ = os.Remove(partPath)
		} else {
			_ = os.Remove(partPath)
		}
	}

	req, err := http.NewRequest(http.MethodGet, fw.URL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "irestore/"+version.Version)
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}

	resp, err := HTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var f *os.File
	var done int64
	total := fw.FileSize
	switch resp.StatusCode {
	case http.StatusPartialContent:
		if offset == 0 {
			return "", fmt.Errorf("unexpected HTTP 206 without Range")
		}
		f, err = os.OpenFile(partPath, os.O_WRONLY|os.O_APPEND, 0o644)
		done = offset
		if total == 0 && resp.ContentLength > 0 {
			total = offset + resp.ContentLength
		}
	case http.StatusOK:
		f, err = os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		done = 0
		if total == 0 && resp.ContentLength > 0 {
			total = resp.ContentLength
		}
	default:
		return "", fmt.Errorf("HTTP %d downloading %s", resp.StatusCode, fw.URL)
	}
	if err != nil {
		return "", err
	}

	buf := make([]byte, 1024*1024)
	lastReported := done
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return "", werr
			}
			done += int64(n)
			if onProgress != nil && (done-lastReported >= 4*1024*1024 || (total > 0 && done == total)) {
				lastReported = done
				onProgress(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			return "", rerr
		}
	}
	if err := f.Close(); err != nil {
		return "", err
	}

	if err := verifyFirmwareFile(partPath, fw, nil); err != nil {
		_ = os.Remove(partPath)
		return "", err
	}
	_ = os.Remove(destPath)
	if err := os.Rename(partPath, destPath); err != nil {
		return "", err
	}
	return destPath, nil
}

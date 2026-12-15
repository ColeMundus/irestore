package ipsw

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestLookupAndFetchSigned(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/devices":
			_ = json.NewEncoder(w).Encode([]DeviceModel{
				{
					Name:        "iPhone 16",
					Identifier:  "iPhone17,3",
					BoardConfig: "D47AP",
					CPID:        0x8140,
					BDID:        0x8,
				},
			})
		case "/device/iPhone17,3":
			_ = json.NewEncoder(w).Encode(deviceResponse{
				Identifier: "iPhone17,3",
				Name:       "iPhone 16",
				Firmwares: []FirmwareInfo{
					{Version: "27.3", BuildID: "24C69", Signed: true, FileSize: 100},
					{Version: "27.2", BuildID: "24B119", Signed: false, FileSize: 99},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	oldBase := APIBase
	APIBase = srv.URL
	defer func() { APIBase = oldBase }()

	m, err := LookupModelByHardware(0x8140, 0x8)
	if err != nil {
		t.Fatalf("LookupModelByHardware: %v", err)
	}
	if m.Identifier != "iPhone17,3" {
		t.Fatalf("unexpected model: %+v", m)
	}

	signed, err := FetchSigned("iPhone17,3")
	if err != nil {
		t.Fatalf("FetchSigned: %v", err)
	}
	if len(signed) != 1 || signed[0].BuildID != "24C69" {
		t.Fatalf("unexpected signed list: %+v", signed)
	}
}

func TestDownloadResumeCacheAndHashMismatch(t *testing.T) {
	payload := []byte("0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ")
	sum := sha256Hex(payload)
	var hits int

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		rng := r.Header.Get("Range")
		if rng != "" {
			startStr := strings.TrimSuffix(strings.TrimPrefix(rng, "bytes="), "-")
			start, err := strconv.Atoi(startStr)
			if err != nil || start < 0 || start >= len(payload) {
				http.Error(w, "bad range", http.StatusRequestedRangeNotSatisfiable)
				return
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(payload)-1, len(payload)))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(payload[start:])
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	fw := FirmwareInfo{
		Identifier: "iPhone17,3",
		Version:    "27.3",
		BuildID:    "24C69",
		URL:        srv.URL + "/iPhone17,3_27.3_24C69_Restore.ipsw",
		FileSize:   int64(len(payload)),
		SHA256:     sum,
		Signed:     true,
	}

	dir := t.TempDir()

	p1, err := Download(fw, dir, nil)
	if err != nil {
		t.Fatalf("fresh Download: %v", err)
	}
	got1, _ := os.ReadFile(p1)
	if string(got1) != string(payload) {
		t.Fatalf("payload mismatch")
	}

	prevHits := hits
	p2, err := Download(fw, dir, nil)
	if err != nil || p2 != p1 || hits != prevHits {
		t.Fatalf("expected cached hit without HTTP request: err=%v hits=%d/%d", err, hits, prevHits)
	}

	_ = os.Remove(p1)
	partPath := p1 + ".part"
	if err := os.WriteFile(partPath, payload[:16], 0o644); err != nil {
		t.Fatal(err)
	}
	p3, err := Download(fw, dir, nil)
	if err != nil {
		t.Fatalf("resume Download: %v", err)
	}
	got3, _ := os.ReadFile(p3)
	if string(got3) != string(payload) {
		t.Fatalf("resumed payload mismatch")
	}

	_ = os.Remove(p3)
	badFW := fw
	badFW.SHA256 = strings.Repeat("0", 64)
	if _, err := Download(badFW, dir, nil); err == nil {
		t.Fatalf("expected SHA-256 mismatch error")
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.Base(p3)+".part")); !os.IsNotExist(err) {
		t.Fatalf("expected corrupt .part file to be removed")
	}
}

package ipsw

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleBuildManifest = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>BuildIdentities</key>
	<array>
		<dict>
			<key>ApBoardID</key>
			<string>0x08</string>
			<key>ApChipID</key>
			<string>0x8140</string>
			<key>Info</key>
			<dict>
				<key>DeviceClass</key>
				<string>d47ap</string>
				<key>RestoreBehavior</key>
				<string>Update</string>
				<key>Variant</key>
				<string>Customer Upgrade Install (IPSW)</string>
			</dict>
		</dict>
		<dict>
			<key>ApBoardID</key>
			<string>0x08</string>
			<key>ApChipID</key>
			<string>0x8140</string>
			<key>Info</key>
			<dict>
				<key>DeviceClass</key>
				<string>d47ap</string>
				<key>RestoreBehavior</key>
				<string>Erase</string>
				<key>Variant</key>
				<string>Recovery Customer Install</string>
			</dict>
		</dict>
		<dict>
			<key>ApBoardID</key>
			<string>0x08</string>
			<key>ApChipID</key>
			<string>0x8140</string>
			<key>Info</key>
			<dict>
				<key>DeviceClass</key>
				<string>d47ap</string>
				<key>RestoreBehavior</key>
				<string>Erase</string>
				<key>Variant</key>
				<string>Customer Erase Install (IPSW)</string>
			</dict>
		</dict>
	</array>
	<key>ProductBuildVersion</key>
	<string>24B119</string>
	<key>ProductVersion</key>
	<string>27.2</string>
	<key>SupportedProductTypes</key>
	<array>
		<string>iPhone17,3</string>
	</array>
</dict>
</plist>`

func TestParseBuildManifestAndMatch(t *testing.T) {
	m, err := ParseBuildManifest(strings.NewReader(sampleBuildManifest))
	if err != nil {
		t.Fatalf("ParseBuildManifest: %v", err)
	}
	if m.ProductVersion != "27.2" || m.ProductBuildVersion != "24B119" {
		t.Fatalf("unexpected version: %+v", m)
	}
	if len(m.SupportedProductTypes) != 1 || m.SupportedProductTypes[0] != "iPhone17,3" {
		t.Fatalf("unexpected product types: %+v", m.SupportedProductTypes)
	}
	if len(m.Identities) != 3 {
		t.Fatalf("expected 3 identities, got %d", len(m.Identities))
	}

	id, err := MatchEraseIdentity(m, 0x8140, 0x8)
	if err != nil {
		t.Fatalf("MatchEraseIdentity: %v", err)
	}
	if id.Variant != "Customer Erase Install (IPSW)" || id.DeviceClass != "d47ap" {
		t.Fatalf("unexpected identity: %+v", id)
	}

	updID, err := MatchIdentity(m, 0x8140, 0x8, "Update")
	if err != nil {
		t.Fatalf("MatchIdentity Update: %v", err)
	}
	if updID.Variant != "Customer Upgrade Install (IPSW)" || updID.RestoreBehavior != "Update" {
		t.Fatalf("unexpected update identity: %+v", updID)
	}

	if _, err := MatchIdentity(m, 0x8130, 0x8, "Update"); err == nil {
		t.Fatalf("expected mismatch error for wrong ChipID")
	}
}

func TestInspectAndExtractIPSW(t *testing.T) {
	tmp := t.TempDir()
	ipswPath := filepath.Join(tmp, "test.ipsw")
	f, err := os.Create(ipswPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("BuildManifest.plist")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(sampleBuildManifest))
	w2, err := zw.Create("Firmware/test.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w2.Write([]byte("ok"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	m, err := Inspect(ipswPath)
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if m.ProductBuildVersion != "24B119" {
		t.Fatalf("unexpected build version: %s", m.ProductBuildVersion)
	}

	extDir := filepath.Join(tmp, "out")
	if err := Extract(ipswPath, extDir, nil); err != nil {
		t.Fatalf("Extract: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(extDir, "Firmware", "test.txt"))
	if err != nil || string(b) != "ok" {
		t.Fatalf("extracted file mismatch: %q %v", string(b), err)
	}

	mDir, err := Inspect(extDir)
	if err != nil || mDir.ProductVersion != "27.2" {
		t.Fatalf("Inspect extracted dir failed: %+v %v", mDir, err)
	}
}

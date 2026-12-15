package setup

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestFindEmbeddedCAB(t *testing.T) {
	prefix := bytes.Repeat([]byte{0x90}, 256)
	cab := make([]byte, 128)
	copy(cab[0:4], "MSCF")
	binary.LittleEndian.PutUint32(cab[4:8], 0)
	binary.LittleEndian.PutUint32(cab[8:12], 202489)
	binary.LittleEndian.PutUint32(cab[12:16], 0)
	binary.LittleEndian.PutUint32(cab[16:20], 44)
	binary.LittleEndian.PutUint32(cab[20:24], 0)
	cab[24] = 3
	cab[25] = 1
	binary.LittleEndian.PutUint16(cab[26:28], 1)
	binary.LittleEndian.PutUint16(cab[28:30], 3)

	falseSig := []byte("MSCF\x01\x02\x03\x04\x10\x00\x00\x00")
	blob := append(append(prefix, falseSig...), cab...)

	offset, size, err := FindEmbeddedCAB(bytes.NewReader(blob))
	if err != nil {
		t.Fatalf("FindEmbeddedCAB failed: %v", err)
	}
	wantOffset := int64(len(prefix) + len(falseSig))
	if offset != wantOffset || size != 202489 {
		t.Fatalf("got offset=%d size=%d, want offset=%d size=202489", offset, size, wantOffset)
	}
}

func TestParseCatalogSearchHTML(t *testing.T) {
	sample := `
	<table>
	  <tr><td><a onclick='goToDetails("33ca8d73-5ef6-45d2-94be-1198e7a74ddc")'>
	    Apple, Inc. USBDevice Driver Update (552.0.0.0)
	  </a></td></tr>
	  <tr><td><a onclick='goToDetails("aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee")'>
	    Other Vendor Network Driver
	  </a></td></tr>
	  <tr><td><a onclick='goToDetails("ec513752-3e72-4ccb-9cb9-c9ab77664300")'>
	    Apple, Inc. - USBDevice - 538.0.0.0
	  </a></td></tr>
	</table>`

	entries := ParseCatalogSearchHTML(sample)
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d: %+v", len(entries), entries)
	}
	if entries[0].GUID != "33ca8d73-5ef6-45d2-94be-1198e7a74ddc" {
		t.Fatalf("unexpected first guid: %s", entries[0].GUID)
	}
}

func TestParseCatalogDownloadHTML(t *testing.T) {
	sample := `downloadInformation[0].files[0].url = 'https://catalog.s.download.windowsupdate.com/c/msdownload/update/driver/drvs/2026/03/abc.cab';`
	urls := ParseCatalogDownloadHTML(sample)
	if len(urls) != 1 || urls[0] != "https://catalog.s.download.windowsupdate.com/c/msdownload/update/driver/drvs/2026/03/abc.cab" {
		t.Fatalf("unexpected urls: %+v", urls)
	}
}

func TestIsTrustedSubject(t *testing.T) {
	allowed := []string{"CN=Apple Inc.", "CN=Microsoft Windows Hardware Compatibility Publisher"}
	if !IsTrustedSubject("CN=Apple Inc., OU=iTunes, O=Apple Inc.", allowed) {
		t.Fatalf("expected Apple Inc. subject to be trusted")
	}
	if IsTrustedSubject("CN=Random Untrusted Publisher", allowed) {
		t.Fatalf("expected untrusted subject to be rejected")
	}
	if IsTrustedSubject("", allowed) {
		t.Fatalf("expected empty subject to be rejected")
	}
}

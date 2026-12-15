package ipsw

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

type BuildIdentity struct {
	ChipID          uint32 `json:"chip_id"`
	ChipIDHex       string `json:"chip_id_hex"`
	BoardID         uint32 `json:"board_id"`
	BoardIDHex      string `json:"board_id_hex"`
	DeviceClass     string `json:"device_class"`
	Variant         string `json:"variant"`
	RestoreBehavior string `json:"restore_behavior"`
}

type Manifest struct {
	ProductVersion        string          `json:"product_version"`
	ProductBuildVersion   string          `json:"product_build_version"`
	SupportedProductTypes []string        `json:"supported_product_types"`
	Identities            []BuildIdentity `json:"identities"`
}

type CachedIPSW struct {
	Path      string    `json:"path"`
	SizeBytes int64     `json:"size_bytes"`
	Manifest  *Manifest `json:"manifest,omitempty"`
	Error     string    `json:"error,omitempty"`
}

func ParseBuildManifest(r io.Reader) (*Manifest, error) {
	dec := xml.NewDecoder(r)
	root, err := parseNextPlistValue(dec)
	if err != nil {
		return nil, err
	}
	dict, ok := root.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("BuildManifest.plist root is not a dict")
	}

	m := &Manifest{
		ProductVersion:      asString(dict["ProductVersion"]),
		ProductBuildVersion: asString(dict["ProductBuildVersion"]),
	}
	if spt, ok := dict["SupportedProductTypes"].([]any); ok {
		for _, v := range spt {
			if s := asString(v); s != "" {
				m.SupportedProductTypes = append(m.SupportedProductTypes, s)
			}
		}
	}
	if bis, ok := dict["BuildIdentities"].([]any); ok {
		for _, item := range bis {
			bi, ok := item.(map[string]any)
			if !ok {
				continue
			}
			chipStr := asString(bi["ApChipID"])
			boardStr := asString(bi["ApBoardID"])
			chipVal, err1 := parseHexOrDec(chipStr)
			boardVal, err2 := parseHexOrDec(boardStr)
			if err1 != nil || err2 != nil {
				continue
			}
			info, _ := bi["Info"].(map[string]any)
			m.Identities = append(m.Identities, BuildIdentity{
				ChipID:          chipVal,
				ChipIDHex:       fmt.Sprintf("0x%X", chipVal),
				BoardID:         boardVal,
				BoardIDHex:      fmt.Sprintf("0x%X", boardVal),
				DeviceClass:     asString(info["DeviceClass"]),
				Variant:         asString(info["Variant"]),
				RestoreBehavior: asString(info["RestoreBehavior"]),
			})
		}
	}
	return m, nil
}

func parseHexOrDec(s string) (uint32, error) {
	v, err := strconv.ParseUint(strings.TrimSpace(s), 0, 32)
	return uint32(v), err
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func parseNextPlistValue(dec *xml.Decoder) (any, error) {
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if se.Name.Local == "plist" {
			return parseNextPlistValue(dec)
		}
		return parsePlistElement(dec, se)
	}
}

func parsePlistElement(dec *xml.Decoder, start xml.StartElement) (any, error) {
	switch start.Name.Local {
	case "dict":
		out := make(map[string]any)
		var pendingKey string
		haveKey := false
		for {
			tok, err := dec.Token()
			if err != nil {
				return nil, err
			}
			switch t := tok.(type) {
			case xml.StartElement:
				if t.Name.Local == "key" {
					var k string
					if err := dec.DecodeElement(&k, &t); err != nil {
						return nil, err
					}
					pendingKey = k
					haveKey = true
				} else {
					val, err := parsePlistElement(dec, t)
					if err != nil {
						return nil, err
					}
					if haveKey {
						out[pendingKey] = val
						haveKey = false
					}
				}
			case xml.EndElement:
				if t.Name.Local == "dict" {
					return out, nil
				}
			}
		}
	case "array":
		var out []any
		for {
			tok, err := dec.Token()
			if err != nil {
				return nil, err
			}
			switch t := tok.(type) {
			case xml.StartElement:
				val, err := parsePlistElement(dec, t)
				if err != nil {
					return nil, err
				}
				out = append(out, val)
			case xml.EndElement:
				if t.Name.Local == "array" {
					return out, nil
				}
			}
		}
	case "string", "data", "date":
		var s string
		if err := dec.DecodeElement(&s, &start); err != nil {
			return nil, err
		}
		return s, nil
	case "integer":
		var s string
		if err := dec.DecodeElement(&s, &start); err != nil {
			return nil, err
		}
		return strings.TrimSpace(s), nil
	case "true":
		if err := skipElement(dec, start.Name.Local); err != nil {
			return nil, err
		}
		return true, nil
	case "false":
		if err := skipElement(dec, start.Name.Local); err != nil {
			return nil, err
		}
		return false, nil
	default:
		if err := skipElement(dec, start.Name.Local); err != nil {
			return nil, err
		}
		return nil, nil
	}
}

func skipElement(dec *xml.Decoder, name string) error {
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		switch tok.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		}
	}
	return nil
}

func Inspect(path string) (*Manifest, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		f, err := os.Open(filepath.Join(path, "BuildManifest.plist"))
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return ParseBuildManifest(f)
	}

	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer zr.Close()

	for _, f := range zr.File {
		if f.Name == "BuildManifest.plist" {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return ParseBuildManifest(rc)
		}
	}
	return nil, fmt.Errorf("BuildManifest.plist not found in %s", path)
}

func DefaultCacheDirs() []string {
	var dirs []string
	if runtime.GOOS == "windows" {
		if appdata := os.Getenv("APPDATA"); appdata != "" {
			dirs = append(dirs,
				filepath.Join(appdata, "Apple Computer", "iTunes", "iPhone Software Updates"),
				filepath.Join(appdata, "Apple Computer", "iTunes", "iPad Software Updates"),
			)
		}
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			dirs = append(dirs, filepath.Join(local, "irestore", "ipsw"))
		}
		return dirs
	}
	if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
		dirs = append(dirs, filepath.Join(cacheDir, "irestore", "ipsw"))
	} else if home, err := os.UserHomeDir(); err == nil && home != "" {
		dirs = append(dirs, filepath.Join(home, ".cache", "irestore", "ipsw"))
	}
	return dirs
}

func FindCached(dirs ...string) []CachedIPSW {
	if len(dirs) == 0 {
		dirs = DefaultCacheDirs()
	}
	var out []CachedIPSW
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".ipsw") {
				continue
			}
			p := filepath.Join(d, e.Name())
			info, err := e.Info()
			var sz int64
			if err == nil {
				sz = info.Size()
			}
			item := CachedIPSW{Path: p, SizeBytes: sz}
			m, merr := Inspect(p)
			if merr != nil {
				item.Error = merr.Error()
			} else {
				item.Manifest = m
			}
			out = append(out, item)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Path < out[j].Path
	})
	return out
}

func MatchIdentity(m *Manifest, chipID, boardID uint32, behavior string) (*BuildIdentity, error) {
	if m == nil {
		return nil, fmt.Errorf("nil manifest")
	}
	preferredVariant := ""
	switch behavior {
	case "Erase":
		preferredVariant = "Customer Erase Install (IPSW)"
	case "Update":
		preferredVariant = "Customer Upgrade Install (IPSW)"
	}
	var fallback *BuildIdentity
	for i := range m.Identities {
		id := &m.Identities[i]
		if id.ChipID != chipID || id.BoardID != boardID {
			continue
		}
		if id.RestoreBehavior != behavior {
			continue
		}
		if preferredVariant != "" && id.Variant == preferredVariant {
			return id, nil
		}
		if fallback == nil {
			fallback = id
		}
	}
	if fallback != nil {
		return fallback, nil
	}
	return nil, fmt.Errorf("no %s build identity for ChipID=0x%X BoardID=0x%X (supported: %v)", behavior, chipID, boardID, m.SupportedProductTypes)
}

func MatchEraseIdentity(m *Manifest, chipID, boardID uint32) (*BuildIdentity, error) {
	return MatchIdentity(m, chipID, boardID, "Erase")
}

func Extract(ipswPath, destDir string, onFile func(done, total int, name string)) error {
	zr, err := zip.OpenReader(ipswPath)
	if err != nil {
		return err
	}
	defer zr.Close()

	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	cleanDest := filepath.Clean(destDir) + string(os.PathSeparator)

	total := len(zr.File)
	for idx, f := range zr.File {
		target := filepath.Join(destDir, f.Name)
		cleanTarget := filepath.Clean(target)
		if !strings.HasPrefix(cleanTarget, cleanDest) && cleanTarget != filepath.Clean(destDir) {
			return fmt.Errorf("unsafe zip entry path: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(cleanTarget, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(cleanTarget), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(cleanTarget, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		closeErr := out.Close()
		rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if onFile != nil {
			onFile(idx+1, total, f.Name)
		}
	}
	return nil
}

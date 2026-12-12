package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf16"
)

type sdk33LockEntry struct {
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

var sdk33ApexFiles = []struct {
	apex   string
	module string
	capex  bool
	files  []string
}{
	{
		apex:   "com.android.art.capex",
		module: "com.android.art",
		capex:  true,
		files: []string{
			"javalib/core-oj.jar",
			"javalib/core-libart.jar",
			"javalib/okhttp.jar",
			"javalib/bouncycastle.jar",
			"javalib/apache-xml.jar",
		},
	},
	{
		apex:   "com.android.conscrypt.capex",
		module: "com.android.conscrypt",
		capex:  true,
		files:  []string{"javalib/conscrypt.jar"},
	},
	{
		apex:   "com.android.i18n.apex",
		module: "com.android.i18n",
		capex:  false,
		files:  []string{"javalib/core-icu4j.jar", "etc/icu/icudt70l.dat"},
	},
	{
		apex:   "com.android.tzdata.apex",
		module: "com.android.tzdata",
		capex:  false,
		files: []string{
			"etc/icu/icu_tzdata.dat",
			"etc/tz/telephonylookup.xml",
			"etc/tz/tz_version",
			"etc/tz/tzdata",
			"etc/tz/tzlookup.xml",
		},
	},
}

// runSDK33 extracts and SHA-256-verifies the 13 locked Android 33 boot
// JARs and ICU/tzdata files from the public Google SDK system image ZIP without
// WSL, Python or external ext4 tools.
func runSDK33(args []string) error {
	fs := flag.NewFlagSet("sdk33", flag.ContinueOnError)
	url := fs.String("url", "https://dl.google.com/android/repository/sys-img/android/arm64-v8a-33_r02.zip", "SDK 33 ARM64 system image ZIP URL")
	zipSHA := fs.String("zip-sha256", "55ba9a20d473dd5351c77342016956342c40375f3e073b65a43dc9db13ccc5c6", "expected SHA-256 of the SDK ZIP")
	zipCache := fs.String("zip-cache", "", "path to cache or reuse the SDK ZIP")
	extraZip := fs.String("extra-zip", "", "optional existing local SDK ZIP path to check before downloading")
	deleteZip := fs.Bool("delete-zip", false, "delete downloaded zip-cache after verified extraction")
	lockPath := fs.String("lock", "tests/windows-arm64/art/sdk33-runtime.sha256.json", "SDK 33 runtime inputs lock JSON")
	outDir := fs.String("out", "build/windows-arm64/deps/art/inputs", "output directory for verified boot inputs")
	if err := fs.Parse(args); err != nil {
		return err
	}

	lock, err := readSDK33Lock(*lockPath)
	if err != nil {
		return err
	}
	if sdk33InputsValid(*outDir, lock) {
		fmt.Printf("[artprep] SDK 33 runtime inputs verified (cached): %s\n", *outDir)
		return nil
	}

	zipPath := ""
	downloaded := false
	if *extraZip != "" {
		if ok, _ := fileMatchesSHA256(*extraZip, *zipSHA); ok {
			zipPath = *extraZip
			fmt.Printf("[artprep] Reusing verified local SDK 33 ZIP: %s\n", zipPath)
		}
	}
	if zipPath == "" {
		if *zipCache == "" {
			*zipCache = filepath.Join(filepath.Dir(*outDir), "downloads", "arm64-v8a-33_r02.zip")
		}
		if ok, _ := fileMatchesSHA256(*zipCache, *zipSHA); !ok {
			fmt.Printf("[artprep] Downloading SDK 33 ARM64 system image (%s)\n", *url)
			if err := downloadVerified(*url, *zipCache, *zipSHA); err != nil {
				return fmt.Errorf("download SDK 33 image: %w", err)
			}
			downloaded = true
		} else {
			fmt.Printf("[artprep] Reusing cached SDK 33 ZIP: %s\n", *zipCache)
		}
		zipPath = *zipCache
	}

	if err := os.MkdirAll(filepath.Dir(*outDir), 0o755); err != nil {
		return err
	}
	tmpDir, err := os.MkdirTemp(filepath.Dir(*outDir), ".sdk33-stage-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	if err := extractSDK33FromZip(zipPath, tmpDir, lock); err != nil {
		return err
	}
	if err := replaceDir(tmpDir, *outDir); err != nil {
		return err
	}
	if downloaded && *deleteZip {
		_ = os.Remove(zipPath)
	}
	fmt.Printf("[artprep] Verified %d SDK 33 DEX and data inputs into %s\n", len(lock), *outDir)
	return nil
}

func readSDK33Lock(path string) (map[string]sdk33LockEntry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read SDK 33 lock %s: %w", path, err)
	}
	var lock map[string]sdk33LockEntry
	if err := json.Unmarshal(raw, &lock); err != nil {
		return nil, fmt.Errorf("parse SDK 33 lock %s: %w", path, err)
	}
	if len(lock) == 0 {
		return nil, errors.New("empty SDK 33 runtime lock")
	}
	return lock, nil
}

func sdk33InputsValid(dir string, lock map[string]sdk33LockEntry) bool {
	receiptBytes, err := os.ReadFile(filepath.Join(dir, "receipt.json"))
	if err != nil {
		return false
	}
	var receipt map[string]sdk33LockEntry
	if err := json.Unmarshal(receiptBytes, &receipt); err != nil || len(receipt) != len(lock) {
		return false
	}
	for rel, want := range lock {
		got, ok := receipt[rel]
		if !ok || got.Bytes != want.Bytes || !strings.EqualFold(got.SHA256, want.SHA256) {
			return false
		}
		full := filepath.Join(dir, filepath.FromSlash(rel))
		st, err := os.Stat(full)
		if err != nil || st.Size() != want.Bytes {
			return false
		}
		if ok, _ := fileMatchesSHA256(full, want.SHA256); !ok {
			return false
		}
	}
	return true
}

func extractSDK33FromZip(zipPath, outDir string, lock map[string]sdk33LockEntry) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("open SDK ZIP: %w", err)
	}
	defer zr.Close()

	var sysEntry *zip.File
	for _, f := range zr.File {
		if f.Name == "arm64-v8a/system.img" || f.Name == "x86_64/system.img" {
			sysEntry = f
			break
		}
	}
	if sysEntry == nil {
		return errors.New("supported system.img not found in SDK 33 ZIP")
	}

	tmpImg := filepath.Join(outDir, ".tmp-system.img")
	fmt.Printf("[artprep] Extracting %s (%d MB) to locate logical system partition\n", sysEntry.Name, sysEntry.UncompressedSize64/(1024*1024))
	if err := extractZipEntryToFile(sysEntry, tmpImg); err != nil {
		return fmt.Errorf("extract system.img: %w", err)
	}
	defer os.Remove(tmpImg)

	imgFile, err := os.Open(tmpImg)
	if err != nil {
		return err
	}
	defer imgFile.Close()
	imgStat, err := imgFile.Stat()
	if err != nil {
		return err
	}

	sysOff, sysSize, err := findSystemExtent(imgFile, imgStat.Size())
	if err != nil {
		return fmt.Errorf("locate system partition: %w", err)
	}
	fmt.Printf("[artprep] Located logical system ext4 partition (offset=%d bytes=%d)\n", sysOff, sysSize)
	sysReader := io.NewSectionReader(imgFile, sysOff, sysSize)
	sysFS, err := OpenExt4(sysReader, sysSize)
	if err != nil {
		return fmt.Errorf("open system ext4: %w", err)
	}

	receipt := make(map[string]sdk33LockEntry, len(lock))
	for _, mod := range sdk33ApexFiles {
		apexPath := "/system/apex/" + mod.apex
		apexBytes, err := sysFS.ReadFile(apexPath)
		if err != nil {
			return fmt.Errorf("read %s from system.ext4: %w", apexPath, err)
		}
		expanded := apexBytes
		if mod.capex {
			expanded, err = readZipMemberBytes(apexBytes, "original_apex")
			if err != nil {
				return fmt.Errorf("extract original_apex from %s: %w", mod.apex, err)
			}
		}
		payloadBytes, err := readZipMemberBytes(expanded, "apex_payload.img")
		if err != nil {
			return fmt.Errorf("extract apex_payload.img from %s: %w", mod.apex, err)
		}
		apexFS, err := OpenExt4(bytes.NewReader(payloadBytes), int64(len(payloadBytes)))
		if err != nil {
			return fmt.Errorf("open %s payload ext4: %w", mod.apex, err)
		}
		for _, inner := range mod.files {
			rel := "apex/" + mod.module + "/" + inner
			want, ok := lock[rel]
			if !ok {
				return fmt.Errorf("unexpected extracted path not in lock: %s", rel)
			}
			data, err := apexFS.ReadFile("/" + inner)
			if err != nil {
				return fmt.Errorf("read /%s from %s: %w", inner, mod.apex, err)
			}
			if int64(len(data)) != want.Bytes {
				return fmt.Errorf("%s: byte length mismatch (got %d, want %d)", rel, len(data), want.Bytes)
			}
			sum := sha256.Sum256(data)
			gotHex := hex.EncodeToString(sum[:])
			if !strings.EqualFold(gotHex, want.SHA256) {
				return fmt.Errorf("%s: SHA-256 mismatch (got %s, want %s)", rel, gotHex, want.SHA256)
			}
			if strings.HasSuffix(rel, ".jar") {
				if err := verifyDexJar(data, rel); err != nil {
					return err
				}
			}
			dest := filepath.Join(outDir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(dest, data, 0o644); err != nil {
				return err
			}
			receipt[rel] = sdk33LockEntry{Bytes: int64(len(data)), SHA256: gotHex}
		}
	}

	if len(receipt) != len(lock) {
		return fmt.Errorf("extracted %d inputs, lock expects %d", len(receipt), len(lock))
	}
	keys := make([]string, 0, len(receipt))
	for k := range receipt {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	receiptJSON, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(outDir, "receipt.json"), append(receiptJSON, '\n'), 0o644)
}

// findSystemExtent locates the single linear logical system/system_a extent
// inside an Android GPT + dynamic `super` (LP metadata) disk image.
// Notes: mirrors tests/windows-arm64/art/extract_sdk33_system.py byte-for-byte.
func findSystemExtent(r io.ReaderAt, imageSize int64) (int64, int64, error) {
	const sector = int64(512)
	readAt := func(off, n int64) ([]byte, error) {
		if off < 0 || n < 0 || off+n > imageSize {
			return nil, fmt.Errorf("range [%d, %d) exceeds image size %d", off, off+n, imageSize)
		}
		buf := make([]byte, n)
		if _, err := r.ReadAt(buf, off); err != nil {
			return nil, err
		}
		return buf, nil
	}

	gpt, err := readAt(sector, sector)
	if err != nil {
		return 0, 0, err
	}
	if string(gpt[:8]) != "EFI PART" {
		return 0, 0, errors.New("missing GPT header")
	}
	entriesLBA := binary.LittleEndian.Uint64(gpt[72:80])
	entryCount := binary.LittleEndian.Uint32(gpt[80:84])
	entryWidth := binary.LittleEndian.Uint32(gpt[84:88])
	if entryWidth != 128 || entryCount != 128 {
		return 0, 0, fmt.Errorf("unexpected GPT entry layout (%d x %d)", entryCount, entryWidth)
	}

	superOff := int64(-1)
	for i := uint32(0); i < entryCount; i++ {
		entry, err := readAt(int64(entriesLBA)*sector+int64(i)*int64(entryWidth), int64(entryWidth))
		if err != nil {
			return 0, 0, err
		}
		if decodeUTF16LEZ(entry[56:]) == "super" {
			superOff = int64(binary.LittleEndian.Uint64(entry[32:40])) * sector
			break
		}
	}
	if superOff < 0 {
		return 0, 0, errors.New("missing super partition in GPT")
	}

	headerOff := superOff + 3*4096
	start, err := readAt(headerOff, 128)
	if err != nil {
		return 0, 0, err
	}
	magic := binary.LittleEndian.Uint32(start[0:4])
	major := binary.LittleEndian.Uint16(start[4:6])
	minor := binary.LittleEndian.Uint16(start[6:8])
	headerSize := binary.LittleEndian.Uint32(start[8:12])
	if magic != 0x414C5030 || major != 10 || minor > 2 || (headerSize != 128 && headerSize != 256) {
		return 0, 0, fmt.Errorf("unsupported super metadata header magic=0x%x v=%d.%d size=%d", magic, major, minor, headerSize)
	}
	header, err := readAt(headerOff, int64(headerSize))
	if err != nil {
		return 0, 0, err
	}
	hdrForHash := make([]byte, len(header))
	copy(hdrForHash, header)
	clear(hdrForHash[12:44])
	hdrSum := sha256.Sum256(hdrForHash)
	if !bytes.Equal(hdrSum[:], header[12:44]) {
		return 0, 0, errors.New("super metadata header checksum mismatch")
	}
	tablesSize := binary.LittleEndian.Uint32(header[44:48])
	if tablesSize > 1024*1024 {
		return 0, 0, fmt.Errorf("unexpected super metadata tables size %d", tablesSize)
	}
	tables, err := readAt(headerOff+int64(headerSize), int64(tablesSize))
	if err != nil {
		return 0, 0, err
	}
	tblSum := sha256.Sum256(tables)
	if !bytes.Equal(tblSum[:], header[48:80]) {
		return 0, 0, errors.New("super metadata table checksum mismatch")
	}

	partsOff := binary.LittleEndian.Uint32(header[80:84])
	partsCount := binary.LittleEndian.Uint32(header[84:88])
	partWidth := binary.LittleEndian.Uint32(header[88:92])
	extentsOff := binary.LittleEndian.Uint32(header[92:96])
	extentsCount := binary.LittleEndian.Uint32(header[96:100])
	extentWidth := binary.LittleEndian.Uint32(header[100:104])
	if partWidth != 52 || extentWidth != 24 ||
		uint64(partsOff)+uint64(partsCount)*uint64(partWidth) > uint64(len(tables)) ||
		uint64(extentsOff)+uint64(extentsCount)*uint64(extentWidth) > uint64(len(tables)) {
		return 0, 0, errors.New("unexpected super metadata table layout")
	}

	for i := uint32(0); i < partsCount; i++ {
		p := tables[partsOff+i*partWidth : partsOff+(i+1)*partWidth]
		name := strings.TrimRight(string(p[:36]), "\x00")
		if name != "system" && name != "system_a" {
			continue
		}
		first := binary.LittleEndian.Uint32(p[40:44])
		count := binary.LittleEndian.Uint32(p[44:48])
		if count != 1 || first >= extentsCount {
			return 0, 0, fmt.Errorf("expected single system extent, got count=%d first=%d", count, first)
		}
		e := tables[extentsOff+first*extentWidth : extentsOff+(first+1)*extentWidth]
		sectors := binary.LittleEndian.Uint64(e[0:8])
		target := binary.LittleEndian.Uint32(e[8:12])
		startSector := binary.LittleEndian.Uint64(e[12:20])
		device := binary.LittleEndian.Uint32(e[20:24])
		if target != 0 || device != 0 {
			return 0, 0, fmt.Errorf("expected linear extent on device 0, got target=%d device=%d", target, device)
		}
		off := superOff + int64(startSector)*sector
		size := int64(sectors) * sector
		if off+size > imageSize {
			return 0, 0, errors.New("system extent exceeds disk image")
		}
		return off, size, nil
	}
	return 0, 0, errors.New("missing logical system partition")
}

func decodeUTF16LEZ(b []byte) string {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[i*2 : i*2+2])
	}
	return strings.TrimRight(string(utf16.Decode(u)), "\x00")
}

func readZipMemberBytes(archive []byte, member string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if f.Name == member {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(rc)
		}
	}
	return nil, fmt.Errorf("member %q not found in zip", member)
}

func verifyDexJar(data []byte, label string) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("%s: invalid zip: %w", label, err)
	}
	foundDex := false
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("%s (%s): open: %w", label, f.Name, err)
		}
		body, rerr := io.ReadAll(rc)
		cerr := rc.Close()
		if rerr != nil {
			return fmt.Errorf("%s (%s): read/CRC failed: %w", label, f.Name, rerr)
		}
		if cerr != nil {
			return fmt.Errorf("%s (%s): close: %w", label, f.Name, cerr)
		}
		if f.Name == "classes.dex" {
			if len(body) < 8 || !bytes.HasPrefix(body, []byte("dex\n")) {
				return fmt.Errorf("%s: invalid classes.dex header", label)
			}
			foundDex = true
		}
	}
	if !foundDex {
		return fmt.Errorf("%s: missing classes.dex", label)
	}
	return nil
}

func extractZipEntryToFile(f *zip.File, dstPath string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, rc)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(dstPath)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(dstPath)
		return closeErr
	}
	return nil
}

func fileMatchesSHA256(path, want string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false, err
	}
	return strings.EqualFold(hex.EncodeToString(h.Sum(nil)), want), nil
}

func sha256FileHex(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func downloadFile(url, dstPath string) error {
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}
	client := &http.Client{Timeout: 10 * time.Minute}
	var lastErr error
	for attempt := 1; attempt <= 4; attempt++ {
		if attempt > 1 {
			time.Sleep(time.Duration(attempt*2) * time.Second)
		}
		tmp := dstPath + ".part"
		_ = os.Remove(tmp)
		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "Windows-ARM64.apk-artprep")
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			lastErr = fmt.Errorf("HTTP %d for %s", resp.StatusCode, url)
			continue
		}
		f, err := os.Create(tmp)
		if err != nil {
			resp.Body.Close()
			return err
		}
		_, copyErr := io.Copy(f, resp.Body)
		closeErr := f.Close()
		resp.Body.Close()
		if copyErr != nil {
			_ = os.Remove(tmp)
			lastErr = copyErr
			continue
		}
		if closeErr != nil {
			_ = os.Remove(tmp)
			lastErr = closeErr
			continue
		}
		if err := os.Rename(tmp, dstPath); err != nil {
			_ = os.Remove(tmp)
			return err
		}
		return nil
	}
	return lastErr
}

func downloadVerified(url, dstPath, wantSHA string) error {
	if err := downloadFile(url, dstPath); err != nil {
		return err
	}
	got, err := sha256FileHex(dstPath)
	if err != nil {
		return err
	}
	if !strings.EqualFold(got, wantSHA) {
		_ = os.Remove(dstPath)
		return fmt.Errorf("SHA-256 mismatch for %s: got %s, want %s", url, got, wantSHA)
	}
	return nil
}

func replaceDir(src, dst string) error {
	backup := ""
	if _, err := os.Stat(dst); err == nil {
		backup = dst + ".old-" + fmt.Sprintf("%d", time.Now().UnixNano())
		if err := os.Rename(dst, backup); err != nil {
			if err := os.RemoveAll(dst); err != nil {
				return err
			}
			backup = ""
		}
	}
	if err := os.Rename(src, dst); err != nil {
		if backup != "" {
			_ = os.Rename(backup, dst)
		}
		return err
	}
	if backup != "" {
		_ = os.RemoveAll(backup)
	}
	return nil
}

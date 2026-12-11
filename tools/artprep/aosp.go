package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

type artDarwinLock struct {
	Base     string `json:"base"`
	Projects map[string]struct {
		Revision string `json:"revision"`
		Remote   string `json:"remote"`
	} `json:"projects"`
	SourcePatches []struct {
		File   string `json:"file"`
		SHA256 string `json:"sha256"`
	} `json:"source_patches"`
	SharedProbe struct {
		Source map[string]string `json:"source"`
	} `json:"shared_probe"`
}

type darwinManifest struct {
	Files []struct {
		Path         string `json:"path"`
		BeforeSHA256 string `json:"before_sha256"`
	} `json:"files"`
}

type aospStamp struct {
	UpstreamCommit string `json:"upstreamCommit"`
	TreeLockSHA256 string `json:"treeLockSha256"`
	WinPatchSHA256 string `json:"winPatchSha256"`
}

type pendingLink struct {
	dst    string
	target string
}

// runAOSP downloads (or reuses cached) pinned art-darwin and public AOSP r84
// project archives, verifies deterministic tree content hashes, unpacks cleanly
// on Windows NTFS without requiring symlink privileges or case-sensitivity,
// applies the high-heap and Windows patches, and checks all 34 pre-Darwin hashes.
func runAOSP(args []string) error {
	fs := flag.NewFlagSet("aosp", flag.ContinueOnError)
	upstreamCommit := fs.String("upstream-commit", "763fab2da2e8609485bc877d2f5c88183a5e1b79", "pinned art-darwin commit SHA")
	upstreamURL := fs.String("upstream-url", "https://github.com/tiann/art-darwin/archive/763fab2da2e8609485bc877d2f5c88183a5e1b79.tar.gz", "art-darwin archive URL")
	upstreamOut := fs.String("upstream-out", "build/windows-arm64/deps/art/art-darwin", "output directory for verified art-darwin checkout")
	archivesDir := fs.String("archives", "build/windows-arm64/deps/art/archives", "directory caching downloaded AOSP project tarballs")
	extraArchives := fs.String("extra-archives", "", "optional local AOSP archive cache directory to reuse")
	treeLockPath := fs.String("tree-lock", "tests/windows-arm64/art/aosp-tree-sha256.json", "deterministic AOSP tree content SHA-256 lock JSON")
	winPatchPath := fs.String("win-patch", "tests/windows-arm64/art/r84-windows.patch", "Windows ART patch applied on top of high-heap r84")
	outDir := fs.String("out", "build/windows-arm64/deps/art/aosp", "output directory for the patched AOSP r84 tree")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if err := ensureArtDarwin(*upstreamURL, *upstreamCommit, *upstreamOut); err != nil {
		return fmt.Errorf("prepare art-darwin: %w", err)
	}
	lock, err := readArtDarwinLock(*upstreamOut)
	if err != nil {
		return err
	}

	treeLockSHA, err := sha256FileHex(*treeLockPath)
	if err != nil {
		return fmt.Errorf("hash tree lock: %w", err)
	}
	winPatchBytes, err := os.ReadFile(*winPatchPath)
	if err != nil {
		return fmt.Errorf("read windows patch: %w", err)
	}
	winPatchLF := bytes.ReplaceAll(winPatchBytes, []byte("\r\n"), []byte("\n"))
	winPatchSum := sha256.Sum256(winPatchLF)
	wantStamp := aospStamp{
		UpstreamCommit: *upstreamCommit,
		TreeLockSHA256: treeLockSHA,
		WinPatchSHA256: hex.EncodeToString(winPatchSum[:]),
	}
	if aospTreeValid(*outDir, wantStamp) {
		fmt.Printf("[artprep] Patched AOSP r84 tree ready (cached): %s\n", *outDir)
		return nil
	}

	var treeLock map[string]string
	rawTreeLock, err := os.ReadFile(*treeLockPath)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(rawTreeLock, &treeLock); err != nil {
		return fmt.Errorf("parse tree lock: %w", err)
	}
	projects := make([]string, 0, len(treeLock))
	for proj := range treeLock {
		if _, ok := lock.Projects[proj]; !ok {
			return fmt.Errorf("project %q in %s missing from art-darwin sources.lock.json", proj, *treeLockPath)
		}
		projects = append(projects, proj)
	}
	sort.Strings(projects)

	if err := os.MkdirAll(*archivesDir, 0o755); err != nil {
		return err
	}
	archivePaths, err := fetchVerifiedAOSPArchives(projects, lock, treeLock, *archivesDir, *extraArchives)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(*outDir), 0o755); err != nil {
		return err
	}
	tmpDir, err := os.MkdirTemp(filepath.Dir(*outDir), ".aosp-stage-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	var links []pendingLink
	for _, proj := range projects {
		projDir := filepath.Join(tmpDir, filepath.FromSlash(proj))
		projLinks, err := extractTarGzNoCaseCollision(archivePaths[proj], projDir)
		if err != nil {
			return fmt.Errorf("extract %s: %w", proj, err)
		}
		for _, l := range projLinks {
			links = append(links, pendingLink{dst: l[0], target: l[1]})
		}
		fmt.Printf("[artprep] Verified and extracted %s\n", proj)
	}

	// Materialize in-tree relative symlinks by copying existing targets so builds
	// never require Windows SeCreateSymbolicLinkPrivilege or WSL.
	if err := materializeRelativeLinks(tmpDir, links); err != nil {
		return err
	}

	if err := runGit(tmpDir, nil, "init", "--quiet"); err != nil {
		return fmt.Errorf("git init in AOSP tree: %w", err)
	}
	for _, rec := range lock.SourcePatches {
		patchPath := filepath.Join(*upstreamOut, filepath.FromSlash(rec.File))
		raw, err := os.ReadFile(patchPath)
		if err != nil {
			return fmt.Errorf("read upstream patch %s: %w", rec.File, err)
		}
		lf := bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
		sum := sha256.Sum256(lf)
		if !strings.EqualFold(hex.EncodeToString(sum[:]), rec.SHA256) {
			return fmt.Errorf("SHA-256 mismatch on upstream patch %s", rec.File)
		}
		if filepath.Base(filepath.Dir(patchPath)) == "highheap" {
			if err := runGit(tmpDir, lf, "-c", "core.autocrlf=false", "apply", "-p2", "--check"); err != nil {
				return fmt.Errorf("check highheap patch %s: %w", rec.File, err)
			}
			if err := runGit(tmpDir, lf, "-c", "core.autocrlf=false", "apply", "-p2"); err != nil {
				return fmt.Errorf("apply highheap patch %s: %w", rec.File, err)
			}
		}
	}

	manifestRaw, err := os.ReadFile(filepath.Join(*upstreamOut, "patches", "darwin", "manifest.json"))
	if err != nil {
		return fmt.Errorf("read art-darwin manifest: %w", err)
	}
	var manifest darwinManifest
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		return fmt.Errorf("parse art-darwin manifest: %w", err)
	}
	for _, item := range manifest.Files {
		target := filepath.Join(tmpDir, filepath.FromSlash(item.Path))
		got, err := sha256FileHex(target)
		if err != nil {
			return fmt.Errorf("hash pre-Darwin file %s: %w", item.Path, err)
		}
		if !strings.EqualFold(got, item.BeforeSHA256) {
			return fmt.Errorf("pre-Darwin hash mismatch for %s (got %s, want %s)", item.Path, got, item.BeforeSHA256)
		}
	}
	fmt.Printf("[artprep] All %d pre-Darwin hashes match the high-heap r84 baseline\n", len(manifest.Files))

	if err := runGit(tmpDir, winPatchLF, "-c", "core.autocrlf=false", "apply", "--check"); err != nil {
		return fmt.Errorf("check r84-windows.patch: %w", err)
	}
	if err := runGit(tmpDir, winPatchLF, "-c", "core.autocrlf=false", "apply"); err != nil {
		return fmt.Errorf("apply r84-windows.patch: %w", err)
	}

	stampBytes, _ := json.MarshalIndent(wantStamp, "", "  ")
	if err := os.WriteFile(filepath.Join(tmpDir, ".artprep-stamp.json"), append(stampBytes, '\n'), 0o644); err != nil {
		return err
	}
	if err := replaceDir(tmpDir, *outDir); err != nil {
		return err
	}
	fmt.Printf("[artprep] Patched AOSP r84 tree ready: %s\n", *outDir)
	return nil
}

func aospTreeValid(dir string, want aospStamp) bool {
	raw, err := os.ReadFile(filepath.Join(dir, ".artprep-stamp.json"))
	if err != nil {
		return false
	}
	var got aospStamp
	if err := json.Unmarshal(raw, &got); err != nil {
		return false
	}
	if got != want {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, "art", "runtime", "runtime.cc"))
	return err == nil
}

func ensureArtDarwin(url, commit, outDir string) error {
	if _, err := verifyArtDarwinDir(outDir); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(outDir), 0o755); err != nil {
		return err
	}
	tmpTar := filepath.Join(filepath.Dir(outDir), "art-darwin-"+commit[:12]+".tar.gz")
	fmt.Printf("[artprep] Downloading pinned art-darwin (%s)\n", commit[:12])
	if err := downloadFile(url, tmpTar); err != nil {
		return err
	}
	defer os.Remove(tmpTar)

	tmpDir, err := os.MkdirTemp(filepath.Dir(outDir), ".art-darwin-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	if err := extractGitHubArchiveStripTop(tmpTar, tmpDir); err != nil {
		return err
	}
	if _, err := verifyArtDarwinDir(tmpDir); err != nil {
		return err
	}
	return replaceDir(tmpDir, outDir)
}

func verifyArtDarwinDir(dir string) (artDarwinLock, error) {
	lock, err := readArtDarwinLock(dir)
	if err != nil {
		return artDarwinLock{}, err
	}
	for _, rec := range lock.SourcePatches {
		p := filepath.Join(dir, filepath.FromSlash(rec.File))
		raw, err := os.ReadFile(p)
		if err != nil {
			return artDarwinLock{}, err
		}
		lf := bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
		sum := sha256.Sum256(lf)
		if !strings.EqualFold(hex.EncodeToString(sum[:]), rec.SHA256) {
			return artDarwinLock{}, fmt.Errorf("art-darwin patch hash mismatch: %s", rec.File)
		}
	}
	for rel, want := range lock.SharedProbe.Source {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		raw, err := os.ReadFile(p)
		if err != nil {
			return artDarwinLock{}, err
		}
		lf := bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
		sum := sha256.Sum256(lf)
		if !strings.EqualFold(hex.EncodeToString(sum[:]), want) {
			return artDarwinLock{}, fmt.Errorf("art-darwin shared probe hash mismatch: %s", rel)
		}
	}
	return lock, nil
}

func readArtDarwinLock(dir string) (artDarwinLock, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "sources.lock.json"))
	if err != nil {
		return artDarwinLock{}, err
	}
	var lock artDarwinLock
	if err := json.Unmarshal(raw, &lock); err != nil {
		return artDarwinLock{}, err
	}
	return lock, nil
}

func fetchVerifiedAOSPArchives(projects []string, lock artDarwinLock, treeLock map[string]string, archivesDir, extraArchives string) (map[string]string, error) {
	results := make(map[string]string, len(projects))
	var mu sync.Mutex
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	var firstErr error

	for _, proj := range projects {
		wg.Add(1)
		go func(proj string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			mu.Lock()
			failed := firstErr != nil
			mu.Unlock()
			if failed {
				return
			}

			name := strings.ReplaceAll(proj, "/", "-") + ".tar.gz"
			wantTree := treeLock[proj]
			var chosen string
			for _, candidate := range []string{
				filepath.Join(archivesDir, name),
				func() string {
					if extraArchives == "" {
						return ""
					}
					return filepath.Join(extraArchives, name)
				}(),
			} {
				if candidate == "" {
					continue
				}
				if got, err := tarGzTreeSHA256(candidate); err == nil && strings.EqualFold(got, wantTree) {
					chosen = candidate
					break
				}
			}
			if chosen == "" {
				dst := filepath.Join(archivesDir, name)
				rec := lock.Projects[proj]
				url := strings.TrimRight(rec.Remote, "/") + "/+archive/" + rec.Revision + ".tar.gz"
				fmt.Printf("[artprep] Fetching AOSP %s (%s)\n", proj, rec.Revision[:12])
				if err := downloadFile(url, dst); err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = fmt.Errorf("fetch %s: %w", proj, err)
					}
					mu.Unlock()
					return
				}
				got, err := tarGzTreeSHA256(dst)
				if err != nil {
					_ = os.Remove(dst)
					mu.Lock()
					if firstErr == nil {
						firstErr = fmt.Errorf("hash %s: %w", proj, err)
					}
					mu.Unlock()
					return
				}
				if !strings.EqualFold(got, wantTree) {
					_ = os.Remove(dst)
					mu.Lock()
					if firstErr == nil {
						firstErr = fmt.Errorf("tree content SHA-256 mismatch for %s: got %s, want %s", proj, got, wantTree)
					}
					mu.Unlock()
					return
				}
				chosen = dst
			}
			mu.Lock()
			results[proj] = chosen
			mu.Unlock()
		}(proj)
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	return results, nil
}

// tarGzTreeSHA256 computes a deterministic SHA-256 over the sorted regular-file
// contents and symlink targets inside a .tar.gz archive, independent of gzip
// header timestamps and tar mtime/uid/gid metadata.
func tarGzTreeSHA256(archivePath string) (string, error) {
	f, err := os.Open(archivePath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return readerTreeSHA256(f)
}

func readerTreeSHA256(r io.Reader) (string, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return "", err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	type item struct{ name, kind, val string }
	var items []item
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		clean := strings.TrimPrefix(strings.ReplaceAll(h.Name, "\\", "/"), "./")
		if clean == "" || clean == "." {
			continue
		}
		switch h.Typeflag {
		case tar.TypeReg, tar.TypeRegA:
			s := sha256.New()
			if _, err := io.Copy(s, tr); err != nil {
				return "", err
			}
			items = append(items, item{clean, "F", hex.EncodeToString(s.Sum(nil))})
		case tar.TypeSymlink:
			items = append(items, item{clean, "L", h.Linkname})
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].name < items[j].name })
	s := sha256.New()
	for _, it := range items {
		fmt.Fprintf(s, "%s %s %s\n", it.kind, it.name, it.val)
	}
	return hex.EncodeToString(s.Sum(nil)), nil
}

func extractGitHubArchiveStripTop(archivePath, dstDir string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		parts := strings.SplitN(strings.TrimPrefix(h.Name, "./"), "/", 2)
		if len(parts) < 2 || parts[1] == "" {
			continue
		}
		rel := filepath.Clean(filepath.FromSlash(parts[1]))
		if filepath.IsAbs(rel) || strings.HasPrefix(rel, "..") {
			return fmt.Errorf("unsafe archive path %q", h.Name)
		}
		target := filepath.Join(dstDir, rel)
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			out, err := os.Create(target)
			if err != nil {
				return err
			}
			_, cerr := io.Copy(out, tr)
			clErr := out.Close()
			if cerr != nil {
				return cerr
			}
			if clErr != nil {
				return clErr
			}
		}
	}
	return nil
}

func hasWindowsIllegalPathChar(rel string) bool {
	return strings.ContainsAny(rel, "<>:\"|?*")
}

func extractTarGzNoCaseCollision(archivePath, dstDir string) ([][2]string, error) {
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return nil, err
	}
	f, err := os.Open(archivePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	seenLower := map[string]string{}
	var links [][2]string
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		clean := strings.TrimPrefix(strings.ReplaceAll(h.Name, "\\", "/"), "./")
		if clean == "" || clean == "." {
			continue
		}
		rel := filepath.Clean(filepath.FromSlash(clean))
		if filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return nil, fmt.Errorf("unsafe tar member path %q", h.Name)
		}
		if hasWindowsIllegalPathChar(clean) {
			// Skip non-Windows test fixtures with NTFS-illegal characters (e.g. libcore test?.properties);
			// the complete archive tree hash was already verified prior to extraction.
			continue
		}
		target := filepath.Join(dstDir, rel)
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return nil, err
			}
		case tar.TypeReg, tar.TypeRegA:
			low := strings.ToLower(clean)
			if prev, ok := seenLower[low]; ok && prev != clean {
				return nil, fmt.Errorf("case collision on NTFS: %q vs %q", prev, clean)
			}
			seenLower[low] = clean
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return nil, err
			}
			out, err := os.Create(target)
			if err != nil {
				return nil, err
			}
			_, cerr := io.Copy(out, tr)
			clErr := out.Close()
			if cerr != nil {
				return nil, cerr
			}
			if clErr != nil {
				return nil, clErr
			}
		case tar.TypeSymlink:
			links = append(links, [2]string{target, h.Linkname})
		}
	}
	return links, nil
}

func materializeRelativeLinks(treeRoot string, links []pendingLink) error {
	absRoot, err := filepath.Abs(treeRoot)
	if err != nil {
		return err
	}
	rootPrefix := strings.ToLower(absRoot) + string(os.PathSeparator)

	// Run up to 3 passes so chained symlinks resolve cleanly.
	pending := links
	for pass := 0; pass < 3 && len(pending) > 0; pass++ {
		var next []pendingLink
		for _, l := range pending {
			if filepath.IsAbs(l.target) || strings.HasPrefix(l.target, "/") {
				return fmt.Errorf("absolute symlink rejected: %s -> %s", l.dst, l.target)
			}
			resolved := filepath.Clean(filepath.Join(filepath.Dir(l.dst), filepath.FromSlash(l.target)))
			absResolved, err := filepath.Abs(resolved)
			if err != nil {
				return err
			}
			if !strings.HasPrefix(strings.ToLower(absResolved)+string(os.PathSeparator), rootPrefix) &&
				!strings.EqualFold(absResolved, absRoot) {
				return fmt.Errorf("symlink escapes source tree: %s -> %s", l.dst, l.target)
			}
			info, err := os.Stat(absResolved)
			if err != nil {
				// Target might be another symlink materialized in a later pass, or an
				// unextracted non-build project (e.g. .clang-format -> build/soong).
				next = append(next, l)
				continue
			}
			if info.IsDir() {
				if err := copyDirContents(absResolved, l.dst); err != nil {
					return err
				}
			} else {
				if err := copySingleFile(absResolved, l.dst); err != nil {
					return err
				}
			}
		}
		pending = next
	}
	return nil
}

func copySingleFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}

func copyDirContents(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		out := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		return copySingleFile(p, out)
	})
}

func runGit(dir string, stdin []byte, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %s: %w\n%s", strings.Join(args, " "), err, string(out))
	}
	return nil
}

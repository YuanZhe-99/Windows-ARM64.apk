package winapk

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestStorageAndJavaInstall verifies AppData/code storage helpers and private
// Java runtime SHA-256 and native PE enforcement.
func TestStorageAndJavaInstall(t *testing.T) {
	src := t.TempDir()
	pkgDir := AppDataDir(src, "com.example.notes")
	codeDir := filepath.Join(src, "code", "com.example.notes")
	if err := os.MkdirAll(pkgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(codeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "db.sqlite"), make([]byte, 4096), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(codeDir, "classes.jar"), make([]byte, 8192), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := AppDataSize(src, "com.example.notes"); got != 4096 {
		t.Fatalf("AppDataSize = %d, want 4096", got)
	}
	if got := ConvertedCodeSize(src); got != 8192 {
		t.Fatalf("ConvertedCodeSize = %d, want 8192", got)
	}
	extDir := t.TempDir()
	extAPK := filepath.Join(extDir, "notes.apk")
	if err := os.WriteFile(extAPK, []byte("PK\x03\x04dummy-apk-payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	managedAPK, err := CopyAPK(src, "com.example.notes", extAPK)
	if err != nil {
		t.Fatalf("CopyAPK: %v", err)
	}
	// Copying the managed path to itself is a safe no-op.
	if same, err := CopyAPK(src, "com.example.notes", managedAPK); err != nil || same != managedAPK {
		t.Fatalf("CopyAPK(self) = (%q, %v), want %q", same, err, managedAPK)
	}
	// Deleting the original external APK and clearing converted code leaves the managed APK intact.
	if err := os.Remove(extAPK); err != nil {
		t.Fatal(err)
	}
	if err := ClearConvertedCode(src); err != nil {
		t.Fatal(err)
	}
	if got := ConvertedCodeSize(src); got != 0 {
		t.Fatalf("ConvertedCodeSize after clear = %d, want 0", got)
	}
	if b, err := os.ReadFile(managedAPK); err != nil || string(b) != "PK\x03\x04dummy-apk-payload" {
		t.Fatalf("managed APK after ClearConvertedCode = (%q, %v)", b, err)
	}
	dst := t.TempDir()
	if err := MoveDataDir(src, dst); err != nil {
		t.Fatal(err)
	}
	if got := AppDataSize(dst, "com.example.notes"); got != 4096 {
		t.Fatalf("AppDataSize after move = %d, want 4096", got)
	}
	movedAPK, err := ManagedAPKPath(dst, "com.example.notes")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(movedAPK); err != nil {
		t.Fatalf("managed APK missing after MoveDataDir: %v", err)
	}
	if err := RemoveManagedAPK(dst, "com.example.notes"); err != nil {
		t.Fatalf("RemoveManagedAPK: %v", err)
	}
	if _, err := os.Stat(movedAPK); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("managed APK still exists after RemoveManagedAPK: %v", err)
	}
	if got := AppDataSize(dst, "com.example.notes"); got != 4096 {
		t.Fatalf("AppDataSize changed after RemoveManagedAPK = %d, want 4096", got)
	}
	if _, err := CopyAPK(dst, "com.example.notes", movedAPK); err == nil {
		t.Fatal("expected error copying missing APK")
	}
	if err := ClearAppArtifacts(dst, "com.example.notes"); err != nil {
		t.Fatalf("ClearAppArtifacts: %v", err)
	}
	if got := AppDataSize(dst, "com.example.notes"); got != 0 {
		t.Fatalf("AppDataSize after ClearAppArtifacts = %d, want 0", got)
	}

	// Build a minimal synthetic ZIP whose jvm.dll header carries ARM64 (0xAA64) or x64 (0x8664).
	makeZip := func(machine uint16) ([]byte, string) {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, err := zw.Create("jdk-21.0.99+1/bin/server/jvm.dll")
		if err != nil {
			t.Fatal(err)
		}
		var pe [128]byte
		pe[0], pe[1] = 'M', 'Z'
		binary.LittleEndian.PutUint32(pe[60:64], 64)
		copy(pe[64:68], "PE\x00\x00")
		binary.LittleEndian.PutUint16(pe[68:70], machine)
		_, _ = w.Write(pe[:])
		_ = zw.Close()
		sum := sha256.Sum256(buf.Bytes())
		return buf.Bytes(), hex.EncodeToString(sum[:])
	}

	nativeZip, nativeSum := makeZip(0xAA64)
	foreignZip, foreignSum := makeZip(0x8664)
	suffix := "-windows-aarch64.zip"
	if runtime.GOARCH == "amd64" {
		nativeZip, foreignZip = foreignZip, nativeZip
		nativeSum, foreignSum = foreignSum, nativeSum
		suffix = "-windows-x64.zip"
	}
	defaultJdkSumPath := "microsoft-jdk-21" + suffix + ".sha256sum.txt"
	name := "microsoft-jdk-21.0.99" + suffix
	alias := "/microsoft-jdk-21.0.99-1" + suffix

	// 1. Negative: wrong SHA-256 is refused before extraction.
	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/"+defaultJdkSumPath {
			_, _ = fmt.Fprintf(w, "%064x  %s\n", 1, name)
			return
		}
		_, _ = w.Write(nativeZip)
	}))
	defer badSrv.Close()
	rt := &Runtime{JavaFeedURL: badSrv.URL}
	if err := rt.InstallJava(context.Background(), filepath.Join(t.TempDir(), "Runtime"), nil); err == nil {
		t.Fatal("expected SHA-256 mismatch error")
	}

	// 2. Negative: foreign PE inside an otherwise valid archive.
	x64Srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/"+defaultJdkSumPath {
			_, _ = fmt.Fprintf(w, "%s  %s\n", foreignSum, name)
			return
		}
		_, _ = w.Write(foreignZip)
	}))
	defer x64Srv.Close()
	rt.JavaFeedURL = x64Srv.URL
	if err := rt.InstallJava(context.Background(), filepath.Join(t.TempDir(), "Runtime"), nil); err == nil {
		t.Fatal("expected foreign PE refusal")
	}

	// 3. Positive extraction & metadata check (without doctor exe set).
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/"+defaultJdkSumPath {
			_, _ = fmt.Fprintf(w, "%s  %s\n", nativeSum, name)
			return
		}
		_, _ = w.Write(nativeZip)
	}))
	defer okSrv.Close()
	rt.JavaFeedURL = okSrv.URL
	target := filepath.Join(t.TempDir(), "Runtime")
	if err := rt.InstallJava(context.Background(), target, nil); err != nil {
		t.Fatalf("InstallJava: %v", err)
	}
	if upd, _, err := rt.CheckJavaUpdate(context.Background(), target); err != nil || upd {
		t.Fatalf("CheckJavaUpdate = (%v, %v), want (false, nil)", upd, err)
	}

	// 4. Redirected checksum alias (e.g. Microsoft hotfix `-1`) picks the
	// redirected archive name over a stale filename inside the sum file.
	redirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + defaultJdkSumPath:
			http.Redirect(w, r, alias+".sha256sum.txt", http.StatusMovedPermanently)
		case alias + ".sha256sum.txt":
			_, _ = fmt.Fprintf(w, "%s  %s\n", nativeSum, name)
		case alias:
			_, _ = w.Write(nativeZip)
		default:
			_, _ = w.Write(foreignZip) // un-suffixed name would fail SHA-256 & PE check
		}
	}))
	defer redirSrv.Close()
	rt.JavaFeedURL = redirSrv.URL
	redirTarget := filepath.Join(t.TempDir(), "RuntimeRedir")
	if err := rt.InstallJava(context.Background(), redirTarget, nil); err != nil {
		t.Fatalf("InstallJava redirect: %v", err)
	}
}

// TestX0Report validates native JVM admission independently of the build machine.
func TestX0Report(t *testing.T) {
	const report = `{"host":{"osArch":"x64","processArch":"x64"},
		"jvm":{"home":"jdk","arch":"x64","started":"ok"},
		"runtime":{"hostArchitecture":"x64","preferredGuestAbi":"x86_64","guestExecution":"off",
		"artFilesArm64":true,"guestNativeProfiles":["N0"]}}`
	r, err := decodeReport([]byte(report), "x64")
	if err != nil || !r.Ready() || r.ArtReady() || r.Machine.PreferredGuestABI != "x86_64" {
		t.Fatalf("X0 report: %+v %v", r, err)
	}
	art := strings.Replace(report, `"artFilesArm64":true`, `"artFilesNative":true`, 1)
	art = strings.Replace(art, `"started":"ok"`, `"started":"not-run"`, 1)
	if r, err := decodeReport([]byte(art), "x64"); err != nil || r.Ready() || !r.ReadyFor(VMART) {
		t.Fatalf("X0 standalone ART: %+v %v", r, err)
	}
	for _, field := range []string{"osArch", "processArch", "hostArchitecture"} {
		bad := strings.Replace(report, `"`+field+`":"x64"`, `"`+field+`":"arm64"`, 1)
		if _, err := decodeReport([]byte(bad), "x64"); !errors.Is(err, ErrHostMismatch) {
			t.Fatalf("%s mismatch: %v", field, err)
		}
	}
	bad := strings.Replace(report, `"arch":"x64"`, `"arch":"arm64"`, 1)
	if r, err := decodeReport([]byte(bad), "x64"); err != nil || r.Ready() {
		t.Fatalf("foreign JVM: %+v %v", r, err)
	}
	args := strings.Join(buildRunArgs(LaunchSpec{Path: "test.apk", GuestABI: "x86_64"}, "pane"), " ")
	if !strings.Contains(args, "--guest-abi=x86_64 --guest-execution=native") || !strings.Contains(args, "--native=off") {
		t.Fatal(args)
	}
}

// TestRealARTRuntimeEmbed verifies the launch and frame contract for the source-owned ART View APK.
func TestRealARTRuntimeEmbed(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "arm64" {
		t.Skip("requires Windows ARM64 host")
	}
	rt := NewRuntime("")
	if rt.Executable() == "" {
		t.Skip("winapk.exe not built")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(rt.Executable()), "art", "framework.jar")); err != nil {
		t.Skip("experimental ART bundle not staged")
	}
	apk := os.Getenv("WINAPK_ART_TEST_APK")
	if apk == "" {
		t.Skip("set WINAPK_ART_TEST_APK to the hello-art-view.apk fixture")
	}
	if _, err := os.Stat(apk); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	type sample struct {
		width, height int
		pixel         color.RGBA
	}
	pixels := make(chan sample, 64)
	ended := make(chan State, 1)
	proc, err := rt.Launch(LaunchSpec{Path: apk, VM: VMART, DataDir: t.TempDir(), Width: 320, Height: 480}, func(s State) {
		if s.Phase == Stopped || s.Phase == Failed {
			select {
			case ended <- s:
			default:
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = proc.Kill() })
	proc.SetFrameHandler(func(img *image.RGBA) {
		w, h := img.Rect.Dx(), img.Rect.Dy()
		select {
		case pixels <- sample{w, h, img.RGBAAt(img.Rect.Min.X+w/2, img.Rect.Min.Y+h/2)}:
		default:
		}
	})
	waitPixel := func(want color.RGBA, previous sample) sample {
		t.Helper()
		for {
			select {
			case s := <-pixels:
				if s.pixel == want && (previous.width == 0 || s.width != previous.width || s.height != previous.height) {
					return s
				}
			case s := <-ended:
				t.Fatalf("ART exited before frame %v: %s (%s), log %s: %v", want, s.Phase, s.Category, s.LogPath, s.Log)
			case <-ctx.Done():
				t.Fatalf("timed out waiting for ART frame %v", want)
			}
		}
	}
	waitPixel(color.RGBA{0xac, 0x68, 0x24, 0xff}, sample{})
	if !proc.Reattach(true) || !proc.Reattach(false) {
		t.Fatal("ART process rejected Reattach")
	}
	proc.SendPointer(PointerDown, 80, 80)
	proc.SendPointer(PointerUp, 80, 80)
	green := color.RGBA{0x11, 0x99, 0x33, 0xff}
	before := waitPixel(green, sample{})
	// Burst-resize to exercise embed.cpp Resize coalescing on a live ART session.
	for _, sz := range [][2]int{{440, 660}, {460, 640}, {480, 620}} {
		if err := proc.Resize(sz[0], sz[1]); err != nil {
			t.Fatal(err)
		}
	}
	resized := waitPixel(green, before)
	for resized.width != 480 || resized.height != 620 {
		resized = waitPixel(green, resized)
	}
	proc.SendText("界")
	waitPixel(color.RGBA{0xcc, 0x77, 0x11, 0xff}, sample{})
	if err := proc.Back(); err != nil {
		t.Fatal(err)
	}
	waitPixel(color.RGBA{0x91, 0x32, 0xb0, 0xff}, sample{})
	if err := proc.Stop(); err != nil {
		t.Fatal(err)
	}
	select {
	case s := <-ended:
		if s.Phase != Stopped || s.ExitCode != 0 {
			t.Fatalf("ART stop: %s (%s), exit %d, log %s", s.Phase, s.Category, s.ExitCode, s.LogPath)
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for ART stop")
	}
}

// TestRealARTGuestGLESEmbed verifies embedded `--embed` RGBA8 frame delivery,
// resize, Reattach and clean Stop for ART + Restricted N2 + ANGLE Direct3D 11
// against the source-owned T11 `hello-guest-gles.apk` fixture.
func TestRealARTGuestGLESEmbed(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "arm64" {
		t.Skip("requires Windows ARM64 host")
	}
	rt := NewRuntime("")
	if rt.Executable() == "" {
		t.Skip("winapk.exe not built")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(rt.Executable()), "art", "framework.jar")); err != nil {
		t.Skip("experimental ART bundle not staged")
	}
	glesApk := filepath.Join("..", "..", "tests", "fixtures", "hello-guest-gles.apk")
	if _, err := os.Stat(glesApk); err != nil {
		t.Skip("hello-guest-gles.apk fixture not built")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	rep, err := rt.Doctor(ctx, "")
	if err != nil || !rep.Machine.AngleArm64 || !rep.Machine.ArtNative {
		t.Skipf("requires bundled ARM64 ANGLE and ART (err=%v angle=%v art=%v)", err, rep.Machine.AngleArm64, rep.Machine.ArtNative)
	}
	hasHardwareD3D11 := false
	for _, f := range rep.Features {
		if f.ID == "gles" && strings.Contains(f.Detail, "Direct3D 11 (OpenGL ES") {
			hasHardwareD3D11 = true
		}
	}
	if !hasHardwareD3D11 {
		t.Skip("requires hardware ANGLE Direct3D 11 desktop GPU")
	}
	if rep.Machine.ArtBase != "android-13.0.0_r84" || rep.Machine.ArtDir == "" || len(rep.Machine.ArtMissing) != 0 {
		t.Fatalf("unexpected Doctor ART metadata: %+v", rep.Machine)
	}
	if !rep.ArtReady() || !rep.ReadyFor(VMART) {
		t.Fatalf("expected ArtReady and ReadyFor(VMART) true: %+v", rep)
	}
	if !HasVCRedist() {
		t.Fatal("expected ARM64 VC++ Redistributable present on host running winapk.exe")
	}
	absDiff := func(a, b int) int {
		if a < b {
			return b - a
		}
		return a - b
	}
	type sample struct {
		w, h int
		c    color.RGBA
	}
	matched := make(chan sample, 32)
	ended := make(chan State, 1)
	var backend atomic.Value
	var lastState atomic.Value
	var lastPixel atomic.Uint32
	var frameCount atomic.Int32
	proc, err := rt.Launch(LaunchSpec{
		Path:     glesApk,
		VM:       VMART,
		DataDir:  t.TempDir(),
		Native:   NativeRestricted,
		Profile:  N2,
		Graphics: "d3d11",
		Width:    360,
		Height:   720,
	}, func(s State) {
		lastState.Store(s)
		if s.Graphics != "" {
			backend.Store(s.Graphics)
		}
		if s.Phase == Stopped || s.Phase == Failed {
			select {
			case ended <- s:
			default:
			}
		}
	})
	if err != nil {
		t.Fatalf("Launch ART GLES embed: %v", err)
	}
	t.Cleanup(func() { _ = proc.Kill() })
	proc.SetFrameHandler(func(img *image.RGBA) {
		w, h := img.Rect.Dx(), img.Rect.Dy()
		c := img.RGBAAt(img.Rect.Min.X+w/2, img.Rect.Min.Y+h/2)
		frameCount.Add(1)
		lastPixel.Store(uint32(c.R)<<24 | uint32(c.G)<<16 | uint32(c.B)<<8 | uint32(c.A))
		if absDiff(int(c.R), 128) <= 8 && c.G <= 4 && absDiff(int(c.B), 128) <= 8 {
			select {
			case matched <- sample{w, h, c}:
			default:
			}
		}
	})
	waitMatch := func(prev sample) sample {
		t.Helper()
		for {
			select {
			case s := <-matched:
				if prev.w == 0 || s.w != prev.w || s.h != prev.h {
					return s
				}
			case st := <-ended:
				t.Fatalf("ART GLES embed ended before frame: %s (%s) exit=%d log=%s: %v", st.Phase, st.Category, st.ExitCode, st.LogPath, st.Log)
			case <-ctx.Done():
				st, _ := lastState.Load().(State)
				t.Fatalf("timed out waiting for embedded ART GLES frame (frames=%d lastPixel=0x%08x phase=%s backend=%s logPath=%s tail=%v)",
					frameCount.Load(), lastPixel.Load(), st.Phase, st.Graphics, st.LogPath, st.Log)
			}
		}
	}
	first := waitMatch(sample{})
	if first.w != 360 || first.h != 720 {
		t.Fatalf("ART GLES embed frame size = %dx%d, want 360x720", first.w, first.h)
	}
	if got, _ := backend.Load().(string); got != "gles-d3d11" {
		t.Fatalf("ART GLES embed backend = %q, want gles-d3d11", got)
	}
	if !proc.Reattach(true) || !proc.Reattach(false) {
		t.Fatal("ART GLES embed rejected Reattach")
	}
	if err := proc.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	select {
	case st := <-ended:
		if st.Phase != Stopped || st.ExitCode != 0 {
			t.Fatalf("ART GLES embed stop: %s (%s) exit=%d log=%s", st.Phase, st.Category, st.ExitCode, st.LogPath)
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for ART GLES embed stop")
	}
}

// TestRealRuntimeEmbed exercises Doctor, Inspect and the Java frame/input/resize/stop
// contract on the matching Windows host with the ABI selected by the front end.
func TestRealRuntimeEmbed(t *testing.T) {
	if runtime.GOOS != "windows" || (runtime.GOARCH != "arm64" && runtime.GOARCH != "amd64") {
		t.Skip("requires Windows ARM64 or AMD64")
	}
	rt := NewRuntime("")
	if rt.Executable() == "" {
		t.Skip("winapk.exe not built")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	rep, err := rt.Doctor(ctx, "")
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if !rep.Ready() || rep.Demo || !rep.Java.Native {
		t.Fatalf("Doctor report not ready: %+v", rep)
	}

	hello := filepath.Join("..", "..", "tests", "fixtures", "hello-java.apk")
	if _, err := os.Stat(hello); err != nil {
		t.Skip("hello-java.apk fixture not built")
	}
	apk, err := rt.Inspect(ctx, hello)
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if apk.Label != "Hello Java" || apk.Verdict != CanRun || apk.Package != "org.winapk.fixture.hello" {
		t.Fatalf("Inspect unexpected APK: %+v", apk)
	}

	var frames atomic.Int32
	firstFrame := make(chan *image.RGBA, 1)
	stopped := make(chan State, 1)

	proc, err := rt.Launch(LaunchSpec{
		Path:     hello,
		GuestABI: rep.Machine.PreferredGuestABI,
		DataDir:  t.TempDir(),
		Native:   NativeOff,
		Width:    360,
		Height:   720,
	}, func(s State) {
		if s.Phase == Stopped || s.Phase == Failed {
			select {
			case stopped <- s:
			default:
			}
		}
	})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	proc.SetFrameHandler(func(img *image.RGBA) {
		if frames.Add(1) == 1 {
			firstFrame <- img
		}
	})

	select {
	case img := <-firstFrame:
		if img.Rect.Dx() <= 0 || img.Rect.Dy() <= 0 {
			t.Fatalf("empty frame bounds: %v", img.Rect)
		}
	case st := <-stopped:
		t.Fatalf("process ended before first frame: phase=%s cat=%s log=%v", st.Phase, st.Category, st.Log)
	case <-ctx.Done():
		_ = proc.Kill()
		t.Fatal("timed out waiting for first embedded RGBA8 frame")
	}

	if !proc.Reattach(true) || !proc.Reattach(false) {
		t.Fatal("Reattach returned false")
	}
	proc.SendPointer(PointerDown, 180, 360)
	proc.SendPointer(PointerUp, 180, 360)
	_ = proc.Resize(720, 360)
	_ = proc.Back()
	if err := proc.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	select {
	case st := <-stopped:
		if st.Phase != Stopped {
			t.Fatalf("expected Stopped, got %s (%s): %v", st.Phase, st.Category, st.Log)
		}
	case <-ctx.Done():
		_ = proc.Kill()
		t.Fatal("timed out waiting for graceful Stop")
	}

	absDiff := func(a, b int) int {
		if a < b {
			return b - a
		}
		return a - b
	}

	glesApk := filepath.Join("..", "..", "tests", "fixtures", "hello-guest-gles.apk")
	if _, err := os.Stat(glesApk); err == nil && rep.Machine.AngleArm64 {
		glesFirst := make(chan *image.RGBA, 1)
		glesDone := make(chan State, 1)
		gp, err := rt.Launch(LaunchSpec{
			Path:     glesApk,
			DataDir:  t.TempDir(),
			Native:   NativeRestricted,
			Profile:  N2,
			Graphics: "d3d11",
			Width:    360,
			Height:   720,
		}, func(s State) {
			if s.Phase == Stopped || s.Phase == Failed {
				select {
				case glesDone <- s:
				default:
				}
			}
		})
		if err != nil {
			t.Fatalf("Launch GLES: %v", err)
		}
		gp.SetFrameHandler(func(img *image.RGBA) {
			c := img.RGBAAt(img.Rect.Dx()/2, img.Rect.Dy()/2)
			// `gles.c` blends 50%-alpha red over opaque blue -> RGBA ~(128, 0, 128, 255).
			if absDiff(int(c.R), 128) <= 8 && c.G <= 4 && absDiff(int(c.B), 128) <= 8 {
				select {
				case glesFirst <- img:
				default:
				}
			}
		})
		select {
		case <-glesFirst:
		case st := <-glesDone:
			t.Fatalf("GLES ended before frame: %s (%s): %v", st.Phase, st.Category, st.Log)
		case <-ctx.Done():
			_ = gp.Kill()
			t.Fatal("timed out waiting for embedded GLES frame")
		}
		_ = gp.Stop()
		<-glesDone
	}

	t.Run("vulkan-wsi", func(t *testing.T) {
		if HostArch() != "arm64" {
			t.Skip("guest execution unavailable on X0")
		}
		vkApk := filepath.Join("..", "..", "tests", "fixtures", "hello-vulkan-wsi.apk")
		if _, err := os.Stat(vkApk); err == nil && rep.Machine.VulkanLoader == "available" && rep.Machine.Win32Surface {
			vkMatched := make(chan *image.RGBA, 1)
			vkDone := make(chan State, 1)
			var lastColor atomic.Uint32
			var lastLog atomic.Value
			vp, err := rt.Launch(LaunchSpec{
				Path:     vkApk,
				DataDir:  t.TempDir(),
				Native:   NativeRestricted,
				Profile:  N2,
				Graphics: "vulkan",
				Width:    360,
				Height:   720,
			}, func(s State) {
				lastLog.Store(s.Log)
				if s.Phase == Stopped || s.Phase == Failed {
					select {
					case vkDone <- s:
					default:
					}
				}
			})
			if err != nil {
				t.Fatalf("Launch Vulkan: %v", err)
			}
			vp.SetFrameHandler(func(img *image.RGBA) {
				c := img.RGBAAt(img.Rect.Dx()/2, img.Rect.Dy()/2)
				lastColor.Store(uint32(c.R)<<24 | uint32(c.G)<<16 | uint32(c.B)<<8 | uint32(c.A))
				// `show_frame(0.75f, 0.125f)` clears swapchain to RGBA ~(191, 64, 32, 255) (distinct from starting window #EFEDF1).
				if absDiff(int(c.R), 191) <= 8 && absDiff(int(c.G), 64) <= 8 && absDiff(int(c.B), 32) <= 8 {
					select {
					case vkMatched <- img:
					default:
					}
				}
			})
			vkTimer := time.NewTimer(15 * time.Second)
			defer vkTimer.Stop()
			select {
			case <-vkMatched:
			case st := <-vkDone:
				t.Fatalf("Vulkan ended before matching WSI frame: %s (%s): %v", st.Phase, st.Category, st.Log)
			case <-vkTimer.C:
				_ = vp.Kill()
				t.Fatalf("timed out waiting for embedded Vulkan WSI frame: lastRGBA=0x%08x log=%v", lastColor.Load(), lastLog.Load())
			}
			_ = vp.Stop()
			<-vkDone
		} else {
			t.Skip("Vulkan WSI fixture or driver unavailable")
		}
	})

	// GPU-P6: verify live pane <-> standalone `Reattach` and landscape rotation `Resize`
	// on both `d3d11` and `vulkan` GPU backends without restarting the runtime process.
	javaGlesApk := filepath.Join("..", "..", "tests", "fixtures", "hello-gles.apk")
	if _, err := os.Stat(javaGlesApk); err == nil && rep.Machine.AngleNative {
		for _, backend := range []string{"d3d11", "vulkan"} {
			if backend == "vulkan" && (rep.Machine.VulkanLoader != "available" || !rep.Machine.Win32Surface) {
				continue
			}
			t.Run(backend, func(t *testing.T) {
				portraitMatched := make(chan struct{}, 1)
				landscapeMatched := make(chan struct{}, 1)
				done := make(chan State, 1)
				p, err := rt.Launch(LaunchSpec{
					Path:     javaGlesApk,
					DataDir:  t.TempDir(),
					Native:   NativeOff,
					Graphics: backend,
					Width:    360,
					Height:   720,
				}, func(s State) {
					if s.Phase == Stopped || s.Phase == Failed {
						select {
						case done <- s:
						default:
						}
					}
				})
				if err != nil {
					t.Fatalf("Launch hello-gles (%s): %v", backend, err)
				}
				p.SetFrameHandler(func(img *image.RGBA) {
					w, h := img.Rect.Dx(), img.Rect.Dy()
					left := img.RGBAAt(w/4, h/2)
					right := img.RGBAAt(3*w/4, h/2)
					// `hello-gles` clears left half to (64, 128, 191) and right half to (191, 64, 128).
					if absDiff(int(left.R), 64) <= 6 && absDiff(int(left.G), 128) <= 6 && absDiff(int(left.B), 191) <= 6 &&
						absDiff(int(right.R), 191) <= 6 && absDiff(int(right.G), 64) <= 6 && absDiff(int(right.B), 128) <= 6 {
						if w == 360 && h == 720 {
							select {
							case portraitMatched <- struct{}{}:
							default:
							}
						} else if w == 720 && h == 360 {
							select {
							case landscapeMatched <- struct{}{}:
							default:
							}
						}
					}
				})
				timer := time.NewTimer(15 * time.Second)
				select {
				case <-portraitMatched:
				case st := <-done:
					timer.Stop()
					t.Fatalf("hello-gles (%s) ended before portrait frame: %s (%s)", backend, st.Phase, st.Category)
				case <-timer.C:
					_ = p.Kill()
					t.Fatalf("hello-gles (%s) timed out waiting for portrait frame", backend)
				}
				timer.Stop()

				if !p.Reattach(true) || !p.Reattach(false) {
					_ = p.Kill()
					t.Fatalf("hello-gles (%s) Reattach roundtrip failed", backend)
				}
				if err := p.Resize(720, 360); err != nil {
					_ = p.Kill()
					t.Fatalf("hello-gles (%s) Resize(720,360): %v", backend, err)
				}
				rotTimer := time.NewTimer(10 * time.Second)
				select {
				case <-landscapeMatched:
				case st := <-done:
					rotTimer.Stop()
					t.Fatalf("hello-gles (%s) ended during rotation: %s (%s)", backend, st.Phase, st.Category)
				case <-rotTimer.C:
					_ = p.Kill()
					t.Fatalf("hello-gles (%s) timed out waiting for rotated 720x360 frame", backend)
				}
				rotTimer.Stop()
				_ = p.Stop()
				<-done
			})
		}
	}
}

// TestARTRefusalKeepsItsCategory: `winapk run --vm=art` refusing an APK it
// can't run (exit 64) reaches Diagnostics as APK_UNSUPPORTED, not as a crash.
func TestARTRefusalKeepsItsCategory(t *testing.T) {
	level, _, _, cat := classifyLogLine("[winapk] APK_UNSUPPORTED: experimental ART needs DEX and restricted mode for guest libraries (N1 with graphics off or N2 with D3D11)")
	if cat != "APK_UNSUPPORTED" || level != "error" {
		t.Fatalf("category %q, level %q", cat, level)
	}
}

// TestBuildRunArgsAndStandaloneParsing verifies runtime-window launches omit
// `--embed`, preserve explicit ART/N2/D3D11 and JVM arguments, and parse
// standalone stderr backend and running cues accurately.
func TestBuildRunArgsAndStandaloneParsing(t *testing.T) {
	hasArg := func(args []string, want string) bool {
		for _, a := range args {
			if a == want {
				return true
			}
		}
		return false
	}

	artStandalone := buildRunArgs(LaunchSpec{
		Path:          "MyAnime.apk",
		VM:            VMART,
		DataDir:       `C:\TestData`,
		Native:        NativeRestricted,
		Profile:       N2,
		Graphics:      "d3d11",
		Width:         400,
		Height:        750,
		RuntimeWindow: true,
	}, "ignored-token")
	if hasArg(artStandalone, "--embed") || hasArg(artStandalone, "ignored-token") {
		t.Fatalf("RuntimeWindow launch passed --embed: %v", artStandalone)
	}
	for _, want := range []string{"run", "MyAnime.apk", "--native=restricted", "--graphics=d3d11", "--size", "400x750", "--vm=art", "--profile=N2", "--data-dir", `C:\TestData`} {
		if !hasArg(artStandalone, want) {
			t.Fatalf("ART standalone args missing %q: %v", want, artStandalone)
		}
	}

	jvmStandalone := buildRunArgs(LaunchSpec{
		Path:          "MyAnime.apk",
		DataDir:       `C:\TestData`,
		Native:        NativeRestricted,
		Profile:       N2,
		Graphics:      "d3d11",
		Width:         412,
		Height:        915,
		RuntimeWindow: true,
	}, "ignored-token")
	if hasArg(jvmStandalone, "--embed") || hasArg(jvmStandalone, "--vm=art") {
		t.Fatalf("JVM standalone args unexpected flag: %v", jvmStandalone)
	}
	for _, want := range []string{"--native=restricted", "--graphics=d3d11", "--profile=N2", "412x915"} {
		if !hasArg(jvmStandalone, want) {
			t.Fatalf("JVM standalone args missing %q: %v", want, jvmStandalone)
		}
	}

	artEmbed := buildRunArgs(LaunchSpec{
		Path:    "hello-art-view.apk",
		VM:      VMART,
		DataDir: `C:\TestData`,
		Width:   412,
		Height:  915,
	}, "tok123")
	for _, want := range []string{"--embed", "tok123", "--native=off", "--graphics=off", "--vm=art"} {
		if !hasArg(artEmbed, want) {
			t.Fatalf("ART embed args missing %q: %v", want, artEmbed)
		}
	}

	if got := parseStandaloneGraphics("[winapk] guest GLES renderer backend=d3d11 name=ANGLE (Qualcomm)"); got != "gles-d3d11" {
		t.Fatalf("parseStandaloneGraphics d3d11 = %q", got)
	}
	if got := parseStandaloneGraphics("[winapk] guest GLES renderer backend=vulkan name=ANGLE (Dozen)"); got != "gles-vulkan" {
		t.Fatalf("parseStandaloneGraphics vulkan = %q", got)
	}
	if got := parseStandaloneGraphics("[winapk] Java GLES request=auto backend=d3d11 renderer=ANGLE"); got != "gles-d3d11" {
		t.Fatalf("parseStandaloneGraphics Java GLES = %q", got)
	}
	if got := parseStandaloneGraphics("[winapk] stage boot"); got != "" {
		t.Fatalf("parseStandaloneGraphics non-graphics = %q", got)
	}
	if !isStandaloneRunningLine("[winapk] window: focus gained") || !isStandaloneRunningLine("[I] Mac.apk.BootClock: [boot-clock] +1000 ms Activity onResume completed MainActivity (main)") {
		t.Fatal("expected running lines to match")
	}
	if isStandaloneRunningLine("[winapk] stage inspect app.apk") {
		t.Fatal("inspect line must not mark process running")
	}
}

func TestBoundedLogFileAndPrune(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "app.log")
	w, err := openBoundedLogFile(logPath, 160)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		if err := w.WriteLine(fmt.Sprintf("line-%02d-payload-0123456789abcdef", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) > 160 {
		t.Fatalf("bounded log size = %d, exceeds 160", len(data))
	}
	if !strings.Contains(string(data), "line-09-") {
		t.Fatalf("newest line lost after trim: %q", string(data))
	}

	now := time.Now()
	for i := 0; i < 5; i++ {
		p := filepath.Join(dir, fmt.Sprintf("old-%d.log", i))
		if err := os.WriteFile(p, make([]byte, 100), 0o600); err != nil {
			t.Fatal(err)
		}
		ts := now.Add(time.Duration(i) * time.Minute)
		_ = os.Chtimes(p, ts, ts)
	}
	pruneLogsDir(dir, 3, 250)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var count int
	var total int64
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".log") {
			count++
			if info, err := e.Info(); err == nil {
				total += info.Size()
			}
		}
	}
	if count > 3 || total > 250 {
		t.Fatalf("pruneLogsDir left count=%d total=%d (want <=3 files, <=250 bytes)", count, total)
	}
}

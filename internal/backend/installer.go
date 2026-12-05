package backend

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const fallbackVersion = "b10305"

// BuildVariant is set at compile time via -ldflags="-X local-ai-lite/internal/backend.BuildVariant=snapdragon".
// Supported values: "default", "universal", "snapdragon".
var BuildVariant = "default"

type InstallProgress struct {
	Active     bool    `json:"active"`
	Stage      string  `json:"stage,omitempty"` // "resolving", "downloading", "extracting", "done"
	Version    string  `json:"version,omitempty"`
	AssetName  string  `json:"asset_name,omitempty"`
	Downloaded int64   `json:"downloaded"`
	Total      int64   `json:"total"`
	Percent    float64 `json:"percent"`
	SpeedBps   int64   `json:"speed_bps"`
	Error      string  `json:"error,omitempty"`
}

type Installer struct {
	binDir string

	mu       sync.RWMutex
	progress InstallProgress
	cancel   context.CancelFunc
}

func NewInstaller(binDir string) *Installer {
	_ = os.MkdirAll(binDir, 0o755)
	return &Installer{binDir: binDir}
}

func (in *Installer) Progress() InstallProgress {
	in.mu.RLock()
	defer in.mu.RUnlock()
	return in.progress
}

func (in *Installer) Cancel() {
	in.mu.Lock()
	cancel := in.cancel
	in.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (in *Installer) StartInstall() error {
	in.mu.Lock()
	if in.progress.Active {
		in.mu.Unlock()
		return errors.New("backend installation already in progress")
	}
	ctx, cancel := context.WithCancel(context.Background())
	in.cancel = cancel
	in.progress = InstallProgress{
		Active: true,
		Stage:  "resolving",
	}
	in.mu.Unlock()

	go in.run(ctx)
	return nil
}

func (in *Installer) run(ctx context.Context) {
	fail := func(err error) {
		log.Printf("[backend-installer] failed: %v", err)
		in.mu.Lock()
		in.progress.Active = false
		in.progress.Stage = ""
		in.progress.SpeedBps = 0
		in.progress.Error = err.Error()
		in.cancel = nil
		in.mu.Unlock()
	}

	version, candidates, err := resolveCandidates(ctx)
	if err != nil {
		fail(err)
		return
	}

	var (
		assetName  string
		tmpArchive string
		dlErr      error
	)
	for _, cand := range candidates {
		log.Printf("[backend-installer] downloading %s (%s)", cand.name, version)
		in.mu.Lock()
		in.progress.Stage = "downloading"
		in.progress.Version = version
		in.progress.AssetName = cand.name
		in.progress.Downloaded = 0
		in.progress.Total = 0
		in.progress.Percent = 0
		in.mu.Unlock()

		tmpPath := filepath.Join(in.binDir, cand.name+".download")
		err := in.downloadFile(ctx, cand.url, tmpPath)
		if err == nil {
			assetName = cand.name
			tmpArchive = tmpPath
			dlErr = nil
			break
		}
		_ = os.Remove(tmpPath)
		dlErr = err
		log.Printf("[backend-installer] candidate %s failed (%v), trying next fallback...", cand.name, err)
	}
	if dlErr != nil {
		fail(dlErr)
		return
	}
	defer os.Remove(tmpArchive)

	in.mu.Lock()
	in.progress.Stage = "extracting"
	in.progress.SpeedBps = 0
	in.progress.Percent = 100
	in.mu.Unlock()

	if strings.HasSuffix(assetName, ".zip") {
		err = extractZip(tmpArchive, in.binDir)
	} else if strings.HasSuffix(assetName, ".tar.gz") || strings.HasSuffix(assetName, ".tgz") {
		err = extractTarGz(tmpArchive, in.binDir)
	} else {
		err = fmt.Errorf("unsupported archive format: %s", assetName)
	}
	if err != nil {
		fail(err)
		return
	}

	log.Printf("[backend-installer] installed llama-server (%s) to %s", version, in.binDir)
	in.mu.Lock()
	in.progress.Active = false
	in.progress.Stage = "done"
	in.progress.Percent = 100
	in.progress.Error = ""
	in.cancel = nil
	in.mu.Unlock()
}

func isTermux() bool {
	return os.Getenv("TERMUX_VERSION") != "" || strings.Contains(os.Getenv("PREFIX"), "com.termux")
}

func hasVulkan() bool {
	if runtime.GOOS == "windows" {
		return true // Vulkan is broadly supported on Windows GPUs
	}
	if runtime.GOOS == "linux" && !isTermux() {
		if _, err := exec.LookPath("vulkaninfo"); err == nil {
			return true
		}
		for _, p := range []string{
			"/usr/lib/x86_64-linux-gnu/libvulkan.so.1",
			"/usr/lib/libvulkan.so.1",
			"/usr/lib64/libvulkan.so.1",
		} {
			if _, err := os.Stat(p); err == nil {
				return true
			}
		}
	}
	return false
}

// targetCandidates returns preferred asset filename suffixes in priority order.
func targetCandidates() ([]string, error) {
	goos := runtime.GOOS
	arch := runtime.GOARCH

	if goos == "android" || (goos == "linux" && arch == "arm64" && (isTermux() || BuildVariant == "snapdragon" || BuildVariant == "universal")) {
		if BuildVariant == "snapdragon" {
			return []string{"-bin-android-arm64-snapdragon.tar.gz", "-bin-android-arm64.tar.gz"}, nil
		}
		return []string{"-bin-android-arm64.tar.gz"}, nil
	}

	switch goos {
	case "linux":
		if arch == "amd64" {
			if hasVulkan() {
				return []string{"-bin-ubuntu-vulkan-x64.tar.gz", "-bin-ubuntu-x64.tar.gz"}, nil
			}
			return []string{"-bin-ubuntu-x64.tar.gz"}, nil
		}
		if arch == "arm64" {
			return []string{"-bin-ubuntu-arm64.tar.gz", "-bin-android-arm64.tar.gz"}, nil
		}
	case "windows":
		if arch == "amd64" {
			return []string{"-bin-win-vulkan-x64.zip", "-bin-win-cpu-x64.zip"}, nil
		}
		if arch == "arm64" {
			return []string{"-bin-win-cpu-arm64.zip"}, nil
		}
	case "darwin":
		if arch == "arm64" {
			return []string{"-bin-macos-arm64.tar.gz"}, nil
		}
		if arch == "amd64" {
			return []string{"-bin-macos-x64.tar.gz"}, nil
		}
	}

	return nil, fmt.Errorf("no prebuilt llama-server binary for %s/%s", goos, arch)
}

type assetCandidate struct {
	name string
	url  string
}

func resolveCandidates(ctx context.Context) (version string, list []assetCandidate, err error) {
	suffixes, err := targetCandidates()
	if err != nil {
		return "", nil, err
	}

	// Try GitHub latest release API first (may be rate-limited on shared/mobile IPs)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/ggml-org/llama.cpp/releases/latest", nil)
	req.Header.Set("User-Agent", "local-ai-lite")
	client := &http.Client{Timeout: 10 * time.Second}

	if resp, rerr := client.Do(req); rerr == nil {
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			var rel struct {
				TagName string `json:"tag_name"`
				Assets  []struct {
					Name               string `json:"name"`
					BrowserDownloadURL string `json:"browser_download_url"`
				} `json:"assets"`
			}
			if json.NewDecoder(resp.Body).Decode(&rel) == nil && strings.HasPrefix(rel.TagName, "b") {
				var matched []assetCandidate
				if BuildVariant == "snapdragon" {
					for _, a := range rel.Assets {
						low := strings.ToLower(a.Name)
						if strings.HasPrefix(low, "llama-") && strings.Contains(low, "snapdragon") && strings.Contains(low, "android") && (strings.HasSuffix(low, ".tar.gz") || strings.HasSuffix(low, ".zip")) {
							matched = append(matched, assetCandidate{name: a.Name, url: a.BrowserDownloadURL})
						}
					}
				}
				for _, suffix := range suffixes {
					for _, a := range rel.Assets {
						if strings.HasPrefix(a.Name, "llama-") && strings.HasSuffix(a.Name, suffix) {
							matched = append(matched, assetCandidate{name: a.Name, url: a.BrowserDownloadURL})
						}
					}
				}
				if len(matched) > 0 {
					return rel.TagName, matched, nil
				}
			}
		}
	}

	// Reliable fallback using known-good verified release (no GitHub API rate limit)
	for _, suffix := range suffixes {
		name := fmt.Sprintf("llama-%s%s", fallbackVersion, suffix)
		url := fmt.Sprintf("https://github.com/ggml-org/llama.cpp/releases/download/%s/%s", fallbackVersion, name)
		list = append(list, assetCandidate{name: name, url: url})
	}
	return fallbackVersion, list, nil
}

func (in *Installer) downloadFile(ctx context.Context, rawURL, dest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "local-ai-lite")

	client := &http.Client{Timeout: 0}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: HTTP %d", resp.StatusCode)
	}

	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()

	total := resp.ContentLength
	var downloaded int64
	buf := make([]byte, 128*1024)
	lastTick := time.Now()
	var bytesSinceTick int64

	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				return werr
			}
			downloaded += int64(n)
			bytesSinceTick += int64(n)

			now := time.Now()
			if elapsed := now.Sub(lastTick); elapsed >= 250*time.Millisecond {
				speed := int64(float64(bytesSinceTick) / elapsed.Seconds())
				pct := 0.0
				if total > 0 {
					pct = float64(downloaded) / float64(total) * 100.0
				}
				in.mu.Lock()
				in.progress.Downloaded = downloaded
				in.progress.Total = total
				in.progress.Percent = float64(int(pct*10+0.5)) / 10
				in.progress.SpeedBps = speed
				in.mu.Unlock()
				lastTick = now
				bytesSinceTick = 0
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				break
			}
			return rerr
		}
	}
	return nil
}

// shouldExtractFile keeps only llama-server and runtime shared libraries to stay super compact.
func shouldExtractFile(name string) bool {
	base := strings.ToLower(filepath.Base(name))
	if base == "llama-server" || base == "llama-server.exe" {
		return true
	}
	if strings.HasSuffix(base, ".dll") || strings.HasSuffix(base, ".dylib") || strings.HasSuffix(base, ".so") || strings.Contains(base, ".so.") {
		return true
	}
	return false
}

func extractTarGz(archivePath, destDir string) error {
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
	foundServer := false

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}

		base := filepath.Base(hdr.Name)
		if !shouldExtractFile(base) {
			continue
		}

		target := filepath.Join(destDir, base)
		if hdr.Typeflag == tar.TypeSymlink {
			_ = os.Remove(target)
			if err := os.Symlink(filepath.Base(hdr.Linkname), target); err != nil {
				return err
			}
			continue
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}

		mode := os.FileMode(0o644)
		if strings.HasPrefix(strings.ToLower(base), "llama-server") {
			mode = 0o755
			foundServer = true
		}

		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, tr); err != nil {
			out.Close()
			return err
		}
		out.Close()
	}

	if !foundServer {
		return errors.New("llama-server binary not found inside archive")
	}
	return nil
}

func extractZip(archivePath, destDir string) error {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer zr.Close()

	foundServer := false
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		base := filepath.Base(f.Name)
		if !shouldExtractFile(base) {
			continue
		}

		rc, err := f.Open()
		if err != nil {
			return err
		}

		mode := os.FileMode(0o644)
		if strings.HasPrefix(strings.ToLower(base), "llama-server") {
			mode = 0o755
			foundServer = true
		}

		target := filepath.Join(destDir, base)
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		out.Close()
		rc.Close()
		if copyErr != nil {
			return copyErr
		}
	}

	if !foundServer {
		return errors.New("llama-server binary not found inside zip archive")
	}
	return nil
}

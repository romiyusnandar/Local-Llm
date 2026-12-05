package models

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type LocalModel struct {
	Filename   string `json:"filename"`
	Path       string `json:"path"`
	SizeBytes  int64  `json:"size_bytes"`
	ModifiedAt int64  `json:"modified_at"`
}

type CatalogEntry struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Filename    string `json:"filename"`
	SizeLabel   string `json:"size_label"`
	RAMHint     string `json:"ram_hint"`
	Description string `json:"description"`
	URL         string `json:"url"`
	Installed   bool   `json:"installed"`
}

type DownloadProgress struct {
	Active     bool    `json:"active"`
	Filename   string  `json:"filename,omitempty"`
	URL        string  `json:"url,omitempty"`
	Downloaded int64   `json:"downloaded"`
	Total      int64   `json:"total"`
	Percent    float64 `json:"percent"`
	SpeedBps   int64   `json:"speed_bps"`
	Error      string  `json:"error,omitempty"`
}

// DefaultCatalog contains compact GGUF models suitable for both PC and Android/Termux.
var DefaultCatalog = []CatalogEntry{
	{
		ID:          "qwen2.5-0.5b-q4",
		Name:        "Qwen 2.5 0.5B Instruct (Q4_K_M)",
		Filename:    "qwen2.5-0.5b-instruct-q4_k_m.gguf",
		SizeLabel:   "~400 MB",
		RAMHint:     "~1 GB RAM (Android / Ultra-lite)",
		Description: "Super cepat & ringan, cocok untuk HP RAM kecil atau testing cepat.",
		URL:         "https://huggingface.co/Qwen/Qwen2.5-0.5B-Instruct-GGUF/resolve/main/qwen2.5-0.5b-instruct-q4_k_m.gguf",
	},
	{
		ID:          "qwen2.5-1.5b-q4",
		Name:        "Qwen 2.5 1.5B Instruct (Q4_K_M)",
		Filename:    "qwen2.5-1.5b-instruct-q4_k_m.gguf",
		SizeLabel:   "~1.1 GB",
		RAMHint:     "~2 GB RAM (Android / Laptop)",
		Description: "Seimbang untuk Bahasa Indonesia & Inggris di HP atau laptop tipis.",
		URL:         "https://huggingface.co/Qwen/Qwen2.5-1.5B-Instruct-GGUF/resolve/main/qwen2.5-1.5b-instruct-q4_k_m.gguf",
	},
	{
		ID:          "qwen2.5-3b-q4",
		Name:        "Qwen 2.5 3B Instruct (Q4_K_M)",
		Filename:    "qwen2.5-3b-instruct-q4_k_m.gguf",
		SizeLabel:   "~2.1 GB",
		RAMHint:     "~3.5 GB RAM (HP 8GB+ / PC)",
		Description: "Cerdas untuk coding ringan, ringkasan, dan chat harian.",
		URL:         "https://huggingface.co/Qwen/Qwen2.5-3B-Instruct-GGUF/resolve/main/qwen2.5-3b-instruct-q4_k_m.gguf",
	},
	{
		ID:          "llama-3.2-3b-q4",
		Name:        "Llama 3.2 3B Instruct (Q4_K_M)",
		Filename:    "Llama-3.2-3B-Instruct-Q4_K_M.gguf",
		SizeLabel:   "~2.0 GB",
		RAMHint:     "~3.5 GB RAM (HP 8GB+ / PC)",
		Description: "Model ringkas dari Meta, responsif di CPU ARM64 maupun x86.",
		URL:         "https://huggingface.co/bartowski/Llama-3.2-3B-Instruct-GGUF/resolve/main/Llama-3.2-3B-Instruct-Q4_K_M.gguf",
	},
}

type Manager struct {
	dir string

	mu       sync.RWMutex
	progress DownloadProgress
	cancel   context.CancelFunc
}

func NewManager(dir string) *Manager {
	_ = os.MkdirAll(dir, 0o755)
	return &Manager{dir: dir}
}

func (m *Manager) ListLocal() ([]LocalModel, error) {
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		return nil, err
	}
	out := make([]LocalModel, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".gguf") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, LocalModel{
			Filename:   e.Name(),
			Path:       filepath.Join(m.dir, e.Name()),
			SizeBytes:  info.Size(),
			ModifiedAt: info.ModTime().UnixMilli(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ModifiedAt > out[j].ModifiedAt
	})
	return out, nil
}

func (m *Manager) Catalog() []CatalogEntry {
	local, _ := m.ListLocal()
	installed := make(map[string]bool, len(local))
	for _, lm := range local {
		installed[lm.Filename] = true
	}
	res := make([]CatalogEntry, len(DefaultCatalog))
	for i, c := range DefaultCatalog {
		c.Installed = installed[c.Filename]
		res[i] = c
	}
	return res
}

func (m *Manager) ResolvePath(filename string) (string, error) {
	clean := filepath.Base(filename)
	if clean == "." || clean == ".." || clean != filename || !strings.HasSuffix(strings.ToLower(clean), ".gguf") {
		return "", errors.New("invalid model filename")
	}
	p := filepath.Join(m.dir, clean)
	if _, err := os.Stat(p); err != nil {
		return "", err
	}
	return p, nil
}

func (m *Manager) Delete(filename string) error {
	p, err := m.ResolvePath(filename)
	if err != nil {
		return err
	}
	return os.Remove(p)
}

func (m *Manager) GetProgress() DownloadProgress {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.progress
}

func (m *Manager) CancelDownload() {
	m.mu.Lock()
	cancel := m.cancel
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (m *Manager) StartDownload(rawURL, filename string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return errors.New("invalid download URL")
	}
	if filename == "" {
		filename = filepath.Base(parsed.Path)
	}
	filename = filepath.Base(filename)
	if !strings.HasSuffix(strings.ToLower(filename), ".gguf") {
		return errors.New("filename must end with .gguf")
	}

	m.mu.Lock()
	if m.progress.Active {
		m.mu.Unlock()
		return errors.New("another download is already in progress")
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.progress = DownloadProgress{
		Active:   true,
		Filename: filename,
		URL:      rawURL,
	}
	m.mu.Unlock()

	go m.runDownload(ctx, rawURL, filename)
	return nil
}

func (m *Manager) runDownload(ctx context.Context, rawURL, filename string) {
	dest := filepath.Join(m.dir, filename)
	part := dest + ".part"

	finish := func(err error) {
		m.mu.Lock()
		m.progress.Active = false
		m.progress.SpeedBps = 0
		if err != nil {
			m.progress.Error = err.Error()
		} else {
			m.progress.Percent = 100
			m.progress.Error = ""
		}
		m.cancel = nil
		m.mu.Unlock()
	}

	var existing int64
	if st, err := os.Stat(part); err == nil {
		existing = st.Size()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		finish(err)
		return
	}
	if existing > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", existing))
	}

	client := &http.Client{Timeout: 0}
	resp, err := client.Do(req)
	if err != nil {
		finish(err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		finish(fmt.Errorf("server returned HTTP %d", resp.StatusCode))
		return
	}

	flags := os.O_CREATE | os.O_WRONLY
	if resp.StatusCode == http.StatusPartialContent && existing > 0 {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
		existing = 0
	}

	out, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		finish(err)
		return
	}

	total := resp.ContentLength
	if total > 0 && existing > 0 {
		total += existing
	}

	downloaded := existing
	buf := make([]byte, 128*1024)
	lastTick := time.Now()
	var bytesSinceTick int64

	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				out.Close()
				finish(werr)
				return
			}
			downloaded += int64(n)
			bytesSinceTick += int64(n)

			now := time.Now()
			if elapsed := now.Sub(lastTick); elapsed >= 300*time.Millisecond {
				speed := int64(float64(bytesSinceTick) / elapsed.Seconds())
				pct := 0.0
				if total > 0 {
					pct = float64(downloaded) / float64(total) * 100.0
				}
				m.mu.Lock()
				m.progress.Downloaded = downloaded
				m.progress.Total = total
				m.progress.Percent = float64(int(pct*10+0.5)) / 10
				m.progress.SpeedBps = speed
				m.mu.Unlock()
				lastTick = now
				bytesSinceTick = 0
			}
		}
		if rerr != nil {
			out.Close()
			if errors.Is(rerr, io.EOF) {
				break
			}
			finish(rerr)
			return
		}
	}

	if err := os.Rename(part, dest); err != nil {
		finish(err)
		return
	}
	m.mu.Lock()
	m.progress.Downloaded = downloaded
	if total > 0 {
		m.progress.Total = total
	}
	m.mu.Unlock()
	finish(nil)
}

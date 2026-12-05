package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"time"

	"local-ai-lite/internal/config"
)

const llamaInternalPort = "18081"

type LLMEngine struct {
	cfg     *config.Config
	manager *Manager

	mu          sync.RWMutex
	cmd         *exec.Cmd
	running     bool
	loading     bool
	activeModel string
	lastUsed    time.Time
	lastErr     string
}

func NewLLM(cfg *config.Config, mgr *Manager) *LLMEngine {
	e := &LLMEngine{
		cfg:     cfg,
		manager: mgr,
	}
	mgr.Register(e)
	return e
}

func (e *LLMEngine) Name() string   { return "llm" }
func (e *LLMEngine) HeavyRAM() bool { return true }

func (e *LLMEngine) LastActivity() time.Time {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.lastUsed
}

func (e *LLMEngine) Touch() {
	e.mu.Lock()
	e.lastUsed = time.Now()
	e.mu.Unlock()
}

// ResolveBinary checks: (1) user setting override, (2) PATH (great for Termux/Linux), (3) dataDir/bin.
func (e *LLMEngine) ResolveBinary() (string, bool) {
	if custom := e.cfg.GetSettings().LlamaBinaryPath; custom != "" {
		if _, err := os.Stat(custom); err == nil {
			return custom, true
		}
	}

	names := []string{"llama-server"}
	if runtime.GOOS == "windows" {
		names = []string{"llama-server.exe"}
	}

	for _, name := range names {
		if p, err := exec.LookPath(name); err == nil {
			return p, true
		}
		localPath := filepath.Join(e.cfg.BinDir(), name)
		if _, err := os.Stat(localPath); err == nil {
			return localPath, true
		}
	}
	return "", false
}

func (e *LLMEngine) Status() Status {
	binPath, found := e.ResolveBinary()

	e.mu.RLock()
	defer e.mu.RUnlock()

	var idleSec int64
	var lastUsedMs int64
	if !e.lastUsed.IsZero() {
		lastUsedMs = e.lastUsed.UnixMilli()
		if e.running {
			idleSec = int64(time.Since(e.lastUsed).Seconds())
		}
	}

	return Status{
		Name:        "llm",
		Running:     e.running,
		Loading:     e.loading,
		ActiveModel: e.activeModel,
		BinaryPath:  binPath,
		BinaryFound: found,
		LastUsedAt:  lastUsedMs,
		IdleSeconds: idleSec,
		Error:       e.lastErr,
	}
}

func (e *LLMEngine) Start(modelFilename, modelPath string) error {
	binPath, found := e.ResolveBinary()
	if !found {
		return errors.New("llama-server binary not found in PATH or data/bin")
	}

	// Unload other heavy engines first (mutual exclusion)
	e.manager.BeforeStart("llm")

	// Stop existing llama-server if running
	_ = e.Stop()

	settings := e.cfg.GetSettings()
	args := []string{
		"-m", modelPath,
		"--host", "127.0.0.1",
		"--port", llamaInternalPort,
		"-c", strconv.Itoa(settings.ContextSize),
		"-ngl", strconv.Itoa(settings.GPULayers),
		"--no-webui",
	}
	if settings.Threads > 0 {
		args = append(args, "-t", strconv.Itoa(settings.Threads))
	}
	if settings.KVCacheType != "" && settings.KVCacheType != "f16" {
		args = append(args, "--cache-type-k", settings.KVCacheType, "--cache-type-v", settings.KVCacheType)
	}
	if settings.Device != "" {
		args = append(args, "--device", settings.Device)
	}

	cmd := exec.Command(binPath, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), libraryPathEnv(e.cfg.BinDir())...)

	e.mu.Lock()
	e.loading = true
	e.lastErr = ""
	e.activeModel = modelFilename
	e.cmd = cmd
	e.mu.Unlock()

	if err := cmd.Start(); err != nil {
		e.mu.Lock()
		e.loading = false
		e.running = false
		e.activeModel = ""
		e.cmd = nil
		e.lastErr = err.Error()
		e.mu.Unlock()
		return err
	}

	// Monitor process exit in background
	go func(c *exec.Cmd) {
		err := c.Wait()
		e.mu.Lock()
		if e.cmd == c {
			e.running = false
			e.loading = false
			e.cmd = nil
			if err != nil {
				e.lastErr = "llama-server exited: " + err.Error()
			}
		}
		e.mu.Unlock()
	}(cmd)

	// Wait for /health up to 60s
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	client := &http.Client{Timeout: 2 * time.Second}
	err := WaitHealthy(ctx, func() bool {
		e.mu.RLock()
		alive := e.cmd == cmd
		e.mu.RUnlock()
		if !alive {
			return false
		}
		resp, err := client.Get("http://127.0.0.1:" + llamaInternalPort + "/health")
		if err != nil {
			return false
		}
		resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	})

	if err != nil {
		_ = e.Stop()
		e.mu.Lock()
		e.lastErr = "timeout waiting for llama-server to become ready"
		e.mu.Unlock()
		return errors.New(e.lastErr)
	}

	e.mu.Lock()
	e.loading = false
	e.running = true
	e.lastUsed = time.Now()
	e.mu.Unlock()

	log.Printf("[llm] loaded %s (ctx=%d, kv=%s, threads=%d)", modelFilename, settings.ContextSize, settings.KVCacheType, settings.Threads)
	return nil
}

func (e *LLMEngine) Stop() error {
	e.mu.Lock()
	cmd := e.cmd
	e.cmd = nil
	e.running = false
	e.loading = false
	e.activeModel = ""
	e.mu.Unlock()

	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	return nil
}

// ProxyChatCompletions forwards an OpenAI-compatible chat/completions request (including SSE streaming).
func (e *LLMEngine) ProxyChatCompletions(w http.ResponseWriter, r *http.Request, body []byte) error {
	e.mu.RLock()
	running := e.running
	e.mu.RUnlock()
	if !running {
		return errors.New("LLM engine is not running; load a model first")
	}

	e.Touch()

	req, err := http.NewRequestWithContext(
		r.Context(),
		http.MethodPost,
		"http://127.0.0.1:"+llamaInternalPort+"/v1/chat/completions",
		bytes.NewReader(body),
	)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 0}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to reach llama-server: %w", err)
	}
	defer resp.Body.Close()

	for k, vals := range resp.Header {
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(resp.StatusCode)

	flusher, canFlush := w.(http.Flusher)
	buf := make([]byte, 4096)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				break
			}
			if canFlush {
				flusher.Flush()
			}
			e.Touch()
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				break
			}
			break
		}
	}
	return nil
}

func libraryPathEnv(binDir string) []string {
	switch runtime.GOOS {
	case "linux", "android":
		var envs []string
		if cur := os.Getenv("LD_LIBRARY_PATH"); cur != "" {
			envs = append(envs, "LD_LIBRARY_PATH="+binDir+":"+cur)
		} else {
			envs = append(envs, "LD_LIBRARY_PATH="+binDir)
		}
		// Required by Qualcomm Hexagon NPU (HTP) to discover libggml-htp-vNN.so
		if cur := os.Getenv("ADSP_LIBRARY_PATH"); cur != "" {
			envs = append(envs, "ADSP_LIBRARY_PATH="+binDir+";"+cur)
		} else {
			envs = append(envs, "ADSP_LIBRARY_PATH="+binDir+";/system/lib/rfsa/adsp;/system/vendor/lib/rfsa/adsp;/dsp")
		}
		return envs
	case "darwin":
		cur := os.Getenv("DYLD_LIBRARY_PATH")
		if cur != "" {
			return []string{"DYLD_LIBRARY_PATH=" + binDir + ":" + cur}
		}
		return []string{"DYLD_LIBRARY_PATH=" + binDir}
	default:
		return nil
	}
}

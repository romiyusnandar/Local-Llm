package engine

import (
	"context"
	"log"
	"sync"
	"time"

	"local-ai-lite/internal/config"
)

// Status describes the live state of any registered AI engine (llm, stt, tts, img).
type Status struct {
	Name        string `json:"name"`
	Running     bool   `json:"running"`
	Loading     bool   `json:"loading"`
	ActiveModel string `json:"active_model,omitempty"`
	BinaryPath  string `json:"binary_path,omitempty"`
	BinaryFound bool   `json:"binary_found"`
	LastUsedAt  int64  `json:"last_used_at,omitempty"`
	IdleSeconds int64  `json:"idle_seconds,omitempty"`
	Error       string `json:"error,omitempty"`
}

// Engine is the common interface implemented by LLM (and future STT/TTS/Image engines).
type Engine interface {
	Name() string
	HeavyRAM() bool
	Status() Status
	Stop() error
	LastActivity() time.Time
}

// Manager coordinates multiple AI engines with mutual exclusion and idle auto-unload.
type Manager struct {
	cfg     *config.Config
	mu      sync.RWMutex
	engines map[string]Engine
	stopCh  chan struct{}
}

func NewManager(cfg *config.Config) *Manager {
	m := &Manager{
		cfg:     cfg,
		engines: make(map[string]Engine),
		stopCh:  make(chan struct{}),
	}
	go m.idleWatcher()
	return m
}

func (m *Manager) Register(e Engine) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.engines[e.Name()] = e
}

// BeforeStart enforces mutual exclusion: stops other heavy engines to protect RAM/VRAM.
func (m *Manager) BeforeStart(starting string) {
	m.mu.RLock()
	list := make([]Engine, 0, len(m.engines))
	for name, e := range m.engines {
		if name != starting && e.HeavyRAM() {
			list = append(list, e)
		}
	}
	m.mu.RUnlock()

	for _, e := range list {
		if e.Status().Running {
			log.Printf("[engine-manager] unloading %s to free RAM for %s", e.Name(), starting)
			_ = e.Stop()
		}
	}
}

func (m *Manager) AllStatus() map[string]Status {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make(map[string]Status, len(m.engines))
	for name, e := range m.engines {
		out[name] = e.Status()
	}
	return out
}

func (m *Manager) StopAll() {
	select {
	case <-m.stopCh:
	default:
		close(m.stopCh)
	}

	m.mu.RLock()
	list := make([]Engine, 0, len(m.engines))
	for _, e := range m.engines {
		list = append(list, e)
	}
	m.mu.RUnlock()

	for _, e := range list {
		_ = e.Stop()
	}
}

func (m *Manager) idleWatcher() {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-m.stopCh:
			return
		case <-ticker.C:
			mins := m.cfg.GetSettings().IdleTimeoutMinutes
			if mins <= 0 {
				continue
			}
			timeout := time.Duration(mins) * time.Minute

			m.mu.RLock()
			list := make([]Engine, 0, len(m.engines))
			for _, e := range m.engines {
				list = append(list, e)
			}
			m.mu.RUnlock()

			for _, e := range list {
				st := e.Status()
				if !st.Running || st.Loading {
					continue
				}
				last := e.LastActivity()
				if !last.IsZero() && time.Since(last) >= timeout {
					log.Printf("[engine-manager] %s idle for %v, auto-unloading to free RAM", e.Name(), time.Since(last).Round(time.Second))
					_ = e.Stop()
				}
			}
		}
	}
}

// WaitHealthy polls a URL until HTTP 200 or context cancellation.
func WaitHealthy(ctx context.Context, check func() bool) error {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		if check() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

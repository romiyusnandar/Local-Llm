package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

// Settings holds runtime-tunable configuration persisted to settings.json.
type Settings struct {
	IdleTimeoutMinutes int    `json:"idle_timeout_minutes"` // 0 = disabled
	ContextSize        int    `json:"context_size"`         // e.g. 4096
	Threads            int    `json:"threads"`              // 0 = auto
	GPULayers          int    `json:"gpu_layers"`           // 0 = CPU only, 99 = offload all
	KVCacheType        string `json:"kv_cache_type"`        // f16, q8_0, q4_0
	Device             string `json:"device"`               // optional --device (e.g. HTP0, GPUOpenCL, CPU)
	LlamaBinaryPath    string `json:"llama_binary_path"`    // optional override
}

// Config holds process startup config and thread-safe persisted settings.
type Config struct {
	Host    string
	Port    string
	DataDir string

	mu       sync.RWMutex
	settings Settings
}

func DefaultSettings() Settings {
	threads := runtime.NumCPU()
	if threads > 4 {
		threads = threads / 2
	}
	if threads < 1 {
		threads = 1
	}
	return Settings{
		IdleTimeoutMinutes: 5,
		ContextSize:        4096,
		Threads:            threads,
		GPULayers:          0,
		KVCacheType:        "q8_0",
		LlamaBinaryPath:    "",
	}
}

func Load(host, port, dataDir string) (*Config, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	for _, sub := range []string{"models", "bin", "chats"} {
		if err := os.MkdirAll(filepath.Join(dataDir, sub), 0o755); err != nil {
			return nil, err
		}
	}

	cfg := &Config{
		Host:     host,
		Port:     port,
		DataDir:  dataDir,
		settings: DefaultSettings(),
	}

	settingsPath := cfg.SettingsPath()
	if data, err := os.ReadFile(settingsPath); err == nil {
		var s Settings
		if err := json.Unmarshal(data, &s); err == nil {
			cfg.applyDefaults(&s)
			cfg.settings = s
		}
	} else {
		_ = cfg.saveLocked()
	}

	return cfg, nil
}

func (c *Config) applyDefaults(s *Settings) {
	def := DefaultSettings()
	if s.ContextSize <= 0 {
		s.ContextSize = def.ContextSize
	}
	if s.KVCacheType == "" {
		s.KVCacheType = def.KVCacheType
	}
	if s.IdleTimeoutMinutes < 0 {
		s.IdleTimeoutMinutes = 0
	}
	if s.Threads < 0 {
		s.Threads = def.Threads
	}
}

func (c *Config) SettingsPath() string {
	return filepath.Join(c.DataDir, "settings.json")
}

func (c *Config) ModelsDir() string {
	return filepath.Join(c.DataDir, "models")
}

func (c *Config) BinDir() string {
	return filepath.Join(c.DataDir, "bin")
}

func (c *Config) ChatsDir() string {
	return filepath.Join(c.DataDir, "chats")
}

func (c *Config) GetSettings() Settings {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.settings
}

func (c *Config) UpdateSettings(s Settings) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.applyDefaults(&s)
	c.settings = s
	return c.saveLocked()
}

func (c *Config) saveLocked() error {
	b, err := json.MarshalIndent(c.settings, "", "  ")
	if err != nil {
		return err
	}
	tmp := c.SettingsPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, c.SettingsPath())
}

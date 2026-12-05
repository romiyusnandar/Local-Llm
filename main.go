package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"local-ai-lite/internal/backend"
	"local-ai-lite/internal/chat"
	"local-ai-lite/internal/config"
	"local-ai-lite/internal/engine"
	"local-ai-lite/internal/models"
	"local-ai-lite/internal/netfix"
	"local-ai-lite/internal/server"
	"local-ai-lite/internal/sysmon"
)

//go:embed all:web/dist
var embeddedWeb embed.FS

func main() {
	netfix.Init()

	defaultHost := envOr("HOST", "127.0.0.1")
	defaultPort := envOr("PORT", "1420")
	defaultData := envOr("DATA_DIR", defaultDataDir())

	host := flag.String("host", defaultHost, "Bind address (use 0.0.0.0 for LAN)")
	port := flag.String("port", defaultPort, "HTTP port")
	dataDir := flag.String("data", defaultData, "Data directory for models, binaries, and chats")
	noAutoInstall := flag.Bool("no-auto-install", false, "Disable automatic download of llama-server when missing")
	flag.Parse()

	cfg, err := config.Load(*host, *port, *dataDir)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	engineMgr := engine.NewManager(cfg)
	llmEngine := engine.NewLLM(cfg, engineMgr)
	installer := backend.NewInstaller(cfg.BinDir())
	modelMgr := models.NewManager(cfg.ModelsDir())
	chatStore := chat.NewStore(cfg.ChatsDir())
	mon := sysmon.New()

	staticFS, err := fs.Sub(embeddedWeb, "web/dist")
	if err != nil {
		log.Printf("warning: embedded web/dist missing: %v", err)
	}

	srv := server.New(cfg, engineMgr, llmEngine, installer, modelMgr, chatStore, mon, staticFS)
	httpServer := &http.Server{
		Addr:              net.JoinHostPort(*host, *port),
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("Local AI Lite running at http://%s:%s", *host, *port)
		if *host == "0.0.0.0" {
			if ip := firstLANIP(); ip != "" {
				log.Printf("LAN access: http://%s:%s", ip, *port)
			}
		}
		log.Printf("Data dir: %s", cfg.DataDir)
		if bin, ok := llmEngine.ResolveBinary(); ok {
			log.Printf("llama-server detected: %s", bin)
		} else if !*noAutoInstall {
			log.Printf("llama-server not found — starting auto-download in background...")
			_ = installer.StartInstall()
		} else {
			log.Printf("llama-server not found (auto-install disabled; place binary in %s)", cfg.BinDir())
		}

		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server error: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	log.Println("Shutting down...")
	engineMgr.StopAll()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func defaultDataDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "./data"
	}
	return filepath.Join(home, ".local-ai-lite")
}

func firstLANIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP.To4() != nil {
				return fmt.Sprintf("%s", ipnet.IP.String())
			}
		}
	}
	return ""
}

package server

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"local-ai-lite/internal/backend"
	"local-ai-lite/internal/chat"
	"local-ai-lite/internal/config"
	"local-ai-lite/internal/engine"
	"local-ai-lite/internal/models"
	"local-ai-lite/internal/sysmon"
)

type Server struct {
	cfg       *config.Config
	engines   *engine.Manager
	llm       *engine.LLMEngine
	installer *backend.Installer
	models    *models.Manager
	chats     *chat.Store
	sysmon    *sysmon.Monitor
	staticFS  fs.FS
}

func New(
	cfg *config.Config,
	engines *engine.Manager,
	llm *engine.LLMEngine,
	installer *backend.Installer,
	modelMgr *models.Manager,
	chatStore *chat.Store,
	mon *sysmon.Monitor,
	staticFS fs.FS,
) *Server {
	return &Server{
		cfg:       cfg,
		engines:   engines,
		llm:       llm,
		installer: installer,
		models:    modelMgr,
		chats:     chatStore,
		sysmon:    mon,
		staticFS:  staticFS,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// System & Settings
	mux.HandleFunc("GET /api/system/stats", s.handleSystemStats)
	mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	mux.HandleFunc("PUT /api/settings", s.handleUpdateSettings)

	// Engines & Backend Auto-Installer
	mux.HandleFunc("GET /api/engines/status", s.handleEnginesStatus)
	mux.HandleFunc("POST /api/engines/llm/load", s.handleLLMLoad)
	mux.HandleFunc("POST /api/engines/llm/unload", s.handleLLMUnload)
	mux.HandleFunc("GET /api/backend/status", s.handleBackendStatus)
	mux.HandleFunc("POST /api/backend/install", s.handleBackendInstall)
	mux.HandleFunc("POST /api/backend/cancel", s.handleBackendCancel)

	// Models
	mux.HandleFunc("GET /api/models", s.handleListModels)
	mux.HandleFunc("POST /api/models/download", s.handleStartDownload)
	mux.HandleFunc("GET /api/models/download/progress", s.handleDownloadProgress)
	mux.HandleFunc("POST /api/models/download/cancel", s.handleCancelDownload)
	mux.HandleFunc("DELETE /api/models/{filename}", s.handleDeleteModel)

	// Chat & History
	mux.HandleFunc("POST /api/chat/completions", s.handleChatCompletions)
	mux.HandleFunc("GET /api/chats", s.handleListChats)
	mux.HandleFunc("GET /api/chats/{id}", s.handleGetChat)
	mux.HandleFunc("POST /api/chats", s.handleSaveChat)
	mux.HandleFunc("DELETE /api/chats/{id}", s.handleDeleteChat)

	// Embedded SPA static files
	mux.HandleFunc("/", s.handleSPA)

	return withCORS(mux)
}

func (s *Server) handleSystemStats(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"system":          s.sysmon.Snapshot(),
		"engines":         s.engines.AllStatus(),
		"backend_install": s.installer.Progress(),
		"variant":         backend.BuildVariant,
	})
}

func (s *Server) handleBackendStatus(w http.ResponseWriter, r *http.Request) {
	binPath, found := s.llm.ResolveBinary()
	writeJSON(w, http.StatusOK, map[string]any{
		"installed":   found,
		"binary_path": binPath,
		"progress":    s.installer.Progress(),
	})
}

func (s *Server) handleBackendInstall(w http.ResponseWriter, r *http.Request) {
	if err := s.installer.StartInstall(); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, s.installer.Progress())
}

func (s *Server) handleBackendCancel(w http.ResponseWriter, r *http.Request) {
	s.installer.Cancel()
	writeJSON(w, http.StatusOK, map[string]bool{"cancelled": true})
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.cfg.GetSettings())
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var body config.Settings
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if err := s.cfg.UpdateSettings(body); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.cfg.GetSettings())
}

func (s *Server) handleEnginesStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.engines.AllStatus())
}

func (s *Server) handleLLMLoad(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Filename string `json:"filename"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Filename == "" {
		writeErr(w, http.StatusBadRequest, "filename is required")
		return
	}
	modelPath, err := s.models.ResolvePath(req.Filename)
	if err != nil {
		writeErr(w, http.StatusNotFound, "model not found: "+err.Error())
		return
	}
	if err := s.llm.Start(req.Filename, modelPath); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.llm.Status())
}

func (s *Server) handleLLMUnload(w http.ResponseWriter, r *http.Request) {
	_ = s.llm.Stop()
	writeJSON(w, http.StatusOK, s.llm.Status())
}

func (s *Server) handleListModels(w http.ResponseWriter, r *http.Request) {
	local, err := s.models.ListLocal()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"local":    local,
		"catalog":  s.models.Catalog(),
		"download": s.models.GetProgress(),
	})
}

func (s *Server) handleStartDownload(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL      string `json:"url"`
		Filename string `json:"filename"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.URL == "" {
		writeErr(w, http.StatusBadRequest, "url is required")
		return
	}
	if err := s.models.StartDownload(req.URL, req.Filename); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, s.models.GetProgress())
}

func (s *Server) handleDownloadProgress(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.models.GetProgress())
}

func (s *Server) handleCancelDownload(w http.ResponseWriter, r *http.Request) {
	s.models.CancelDownload()
	writeJSON(w, http.StatusOK, map[string]bool{"cancelled": true})
}

func (s *Server) handleDeleteModel(w http.ResponseWriter, r *http.Request) {
	filename := r.PathValue("filename")
	if s.llm.Status().ActiveModel == filename {
		_ = s.llm.Stop()
	}
	if err := s.models.Delete(filename); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) handleChatCompletions(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	if err := s.llm.ProxyChatCompletions(w, r, body); err != nil {
		writeErr(w, http.StatusServiceUnavailable, err.Error())
	}
}

func (s *Server) handleListChats(w http.ResponseWriter, r *http.Request) {
	list, err := s.chats.List()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleGetChat(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	c, err := s.chats.Get(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "chat not found")
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleSaveChat(w http.ResponseWriter, r *http.Request) {
	var c chat.Conversation
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := s.chats.Save(&c); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleDeleteChat(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.chats.Delete(id); err != nil {
		writeErr(w, http.StatusNotFound, "chat not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request) {
	if s.staticFS == nil {
		http.Error(w, "frontend assets not built", http.StatusNotFound)
		return
	}

	reqPath := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if reqPath == "" {
		reqPath = "index.html"
	}

	if f, err := s.staticFS.Open(reqPath); err == nil {
		stat, _ := f.Stat()
		f.Close()
		if stat != nil && !stat.IsDir() {
			http.FileServer(http.FS(s.staticFS)).ServeHTTP(w, r)
			return
		}
	}

	// SPA fallback to index.html
	indexBytes, err := fs.ReadFile(s.staticFS, "index.html")
	if err != nil {
		http.Error(w, "index.html not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(indexBytes)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

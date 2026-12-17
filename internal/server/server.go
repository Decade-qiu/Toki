package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/decade-app/decade/internal/analytics"
	"github.com/decade-app/decade/internal/menubar"
	"github.com/decade-app/decade/ui"
)

const sessionCookieName = "decade_session"

type Backend interface {
	Snapshot(context.Context) (analytics.Snapshot, error)
	Refresh(context.Context) (analytics.RefreshSummary, error)
}

type Server struct {
	backend          Backend
	listener         net.Listener
	httpServer       *http.Server
	baseURL          string
	bootstrapURL     string
	token            string
	settings         *menubar.SettingsStore
	quitMu           sync.RWMutex
	quitHandler      func()
	settingsObserver func(menubar.Settings)
}

func Start(backend Backend, settingsStores ...*menubar.SettingsStore) (*Server, error) {
	if backend == nil {
		return nil, errors.New("server backend is required")
	}
	settings := menubar.NewMemorySettingsStore()
	if len(settingsStores) > 0 && settingsStores[0] != nil {
		settings = settingsStores[0]
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen on loopback: %w", err)
	}
	token, err := randomToken()
	if err != nil {
		_ = listener.Close()
		return nil, err
	}

	baseURL := "http://" + listener.Addr().String()
	instance := &Server{
		backend:      backend,
		listener:     listener,
		baseURL:      baseURL,
		bootstrapURL: baseURL + "/bootstrap/" + token,
		token:        token,
		settings:     settings,
	}
	mux, err := instance.routes()
	if err != nil {
		_ = listener.Close()
		return nil, err
	}
	instance.httpServer = &http.Server{
		Handler:           instance.securityHeaders(mux),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	go func() {
		_ = instance.httpServer.Serve(listener)
	}()
	return instance, nil
}

func (s *Server) BaseURL() string {
	return s.baseURL
}

func (s *Server) BootstrapURL() string {
	return s.bootstrapURL
}

func (s *Server) PopoverURL() string {
	return s.baseURL + "/"
}

func (s *Server) SessionCookie() (string, string) {
	return sessionCookieName, s.token
}

func (s *Server) SetQuitHandler(handler func()) {
	s.quitMu.Lock()
	s.quitHandler = handler
	s.quitMu.Unlock()
}

func (s *Server) SetSettingsObserver(observer func(menubar.Settings)) {
	s.quitMu.Lock()
	s.settingsObserver = observer
	s.quitMu.Unlock()
}

func (s *Server) Stop(ctx context.Context) error {
	if s.httpServer == nil {
		return nil
	}
	return s.httpServer.Shutdown(ctx)
}

func (s *Server) routes() (http.Handler, error) {
	assets, err := ui.FileSystem()
	if err != nil {
		return nil, fmt.Errorf("load embedded UI: %w", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.health)
	mux.HandleFunc("/bootstrap/", s.bootstrap)
	mux.Handle("/api/snapshot", s.requireSession(http.HandlerFunc(s.snapshot)))
	mux.Handle("/api/refresh", s.requireSession(http.HandlerFunc(s.refresh)))
	mux.Handle("/api/settings", s.requireSession(http.HandlerFunc(s.handleSettings)))
	mux.Handle("/api/live-rate", s.requireSession(http.HandlerFunc(s.liveRate)))
	mux.Handle("/api/icon-animation-preview", s.requireSession(http.HandlerFunc(s.iconAnimationPreview)))
	mux.Handle("/api/gacha-daily", s.requireSession(http.HandlerFunc(s.gachaDaily)))
	mux.Handle("/api/quit", s.requireSession(http.HandlerFunc(s.quit)))
	mux.Handle("/diagnostics", s.requireSession(http.HandlerFunc(s.diagnostics)))
	mux.Handle("/", s.requireSession(http.FileServer(http.FS(assets))))
	return mux, nil
}

func (s *Server) health(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		response.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	response.Header().Set("Content-Type", "application/json")
	_, _ = response.Write([]byte(`{"ok":true}`))
}

func (s *Server) bootstrap(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		response.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	provided := strings.TrimPrefix(request.URL.Path, "/bootstrap/")
	if !secureEqual(provided, s.token) {
		http.NotFound(response, request)
		return
	}
	http.SetCookie(response, &http.Cookie{
		Name:     sessionCookieName,
		Value:    s.token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   12 * 60 * 60,
	})
	http.Redirect(response, request, "/", http.StatusSeeOther)
}

func (s *Server) snapshot(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		response.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	snapshot, err := s.backend.Snapshot(request.Context())
	if err != nil {
		writeError(response, http.StatusInternalServerError, err)
		return
	}
	writeJSON(response, http.StatusOK, menubar.Build(snapshot, s.settings.Get(), s.baseURL))
}

func (s *Server) refresh(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		response.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	_, err := s.backend.Refresh(request.Context())
	snapshot, snapshotErr := s.backend.Snapshot(request.Context())
	if snapshotErr != nil {
		writeError(response, http.StatusInternalServerError, snapshotErr)
		return
	}
	payload := struct {
		Snapshot      menubar.Snapshot `json:"snapshot"`
		ReportStatus  string           `json:"report_status"`
		ReportMessage string           `json:"report_message,omitempty"`
	}{
		Snapshot:     menubar.Build(snapshot, s.settings.Get(), s.baseURL),
		ReportStatus: "success",
	}
	if err != nil {
		payload.ReportStatus = "failed"
		payload.ReportMessage = err.Error()
	}
	writeJSON(response, http.StatusOK, payload)
}

func (s *Server) handleSettings(response http.ResponseWriter, request *http.Request) {
	switch request.Method {
	case http.MethodGet:
		writeJSON(response, http.StatusOK, s.settings.Get())
	case http.MethodPut:
		request.Body = http.MaxBytesReader(response, request.Body, 1<<20)
		var next menubar.Settings
		decoder := json.NewDecoder(request.Body)
		if err := decoder.Decode(&next); err != nil {
			writeError(response, http.StatusBadRequest, errors.New("invalid settings payload"))
			return
		}
		saved, err := s.settings.Put(next)
		if err != nil {
			writeError(response, http.StatusInternalServerError, err)
			return
		}
		s.quitMu.RLock()
		observer := s.settingsObserver
		s.quitMu.RUnlock()
		if observer != nil {
			observer(saved.Clone())
		}
		writeJSON(response, http.StatusOK, saved)
	default:
		response.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) liveRate(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		response.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{
		"tps": 0, "tpm": 0, "state": "idle", "basis": "local_events",
		"window_seconds": 60, "active_sessions": 0,
		"sampled_at": time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) iconAnimationPreview(response http.ResponseWriter, request *http.Request) {
	switch request.Method {
	case http.MethodPost:
		writeJSON(response, http.StatusNotImplemented, map[string]any{"active": false, "duration_ms": 0})
	case http.MethodDelete:
		writeJSON(response, http.StatusOK, map[string]any{"active": false, "duration_ms": 0})
	default:
		response.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) gachaDaily(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		response.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{
		"status":  "completed",
		"message": "Toki keeps this skin action local.",
		"result":  map[string]any{"tasks": map[string]any{"ticketsClaimed": 0}},
	})
}

func (s *Server) quit(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		response.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	writeJSON(response, http.StatusOK, map[string]bool{"ok": true})
	s.quitMu.RLock()
	handler := s.quitHandler
	s.quitMu.RUnlock()
	if handler != nil {
		go func() {
			timer := time.NewTimer(100 * time.Millisecond)
			defer timer.Stop()
			<-timer.C
			handler()
		}()
	}
}

func (s *Server) diagnostics(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		response.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	response.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = response.Write([]byte(`<!doctype html><meta charset="utf-8"><title>Toki Diagnostics</title><style>body{font:14px -apple-system;padding:24px;max-width:680px;margin:auto}code{background:#eee;padding:2px 5px;border-radius:4px}</style><h1>Toki Diagnostics</h1><p>Runtime: <code>healthy</code></p><p>All usage snapshots and settings are stored locally in <code>~/Library/Application Support/Toki</code>.</p>`))
}

func (s *Server) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if origin := request.Header.Get("Origin"); origin != "" && origin != s.baseURL {
			writeError(response, http.StatusForbidden, errors.New("origin not allowed"))
			return
		}
		cookie, err := request.Cookie(sessionCookieName)
		if err != nil || !secureEqual(cookie.Value, s.token) {
			writeError(response, http.StatusUnauthorized, errors.New("local session required"))
			return
		}
		next.ServeHTTP(response, request)
	})
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: https:; style-src 'self'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'")
		response.Header().Set("Referrer-Policy", "no-referrer")
		response.Header().Set("X-Content-Type-Options", "nosniff")
		response.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(response, request)
	})
}

func randomToken() (string, error) {
	buffer := make([]byte, 32)
	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("generate local session token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}

func secureEqual(left, right string) bool {
	if len(left) != len(right) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(left), []byte(right)) == 1
}

func writeJSON(response http.ResponseWriter, status int, value any) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.Header().Set("Cache-Control", "no-store")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(value)
}

func writeError(response http.ResponseWriter, status int, err error) {
	writeJSON(response, status, map[string]string{"error": err.Error()})
}

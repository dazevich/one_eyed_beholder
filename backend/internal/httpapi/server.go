package httpapi

import (
	"context"
	"embed"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/azevich/one_eyed_beholder/backend/internal/metrics"
	"github.com/azevich/one_eyed_beholder/backend/internal/restock"
	"github.com/azevich/one_eyed_beholder/backend/internal/store"
)

//go:embed portraits/*.webp
var portraits embed.FS

//go:embed items/*.webp
var itemImages embed.FS

// RestockStatusProvider supplies current warehouse restock schedule and last restock event.
type RestockStatusProvider interface {
	Status(context.Context) (restock.Status, error)
}

type Server struct {
	store   *store.Store
	metrics *metrics.Recorder
	logger  *slog.Logger
	restock RestockStatusProvider
	mux     *http.ServeMux
}

func NewServer(st *store.Store, rec *metrics.Recorder, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	s := &Server{
		store:   st,
		metrics: rec,
		logger:  logger,
		mux:     http.NewServeMux(),
	}
	s.registerRoutes()
	return s
}

func (s *Server) WithRestockStatus(provider RestockStatusProvider) *Server {
	s.restock = provider
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	s.mux.ServeHTTP(w, r.WithContext(ctx))
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)
	if s.metrics != nil {
		s.mux.Handle("GET /metrics", s.metrics.Handler())
	}
	s.mux.HandleFunc("GET /api/v1/adventurers", s.handleListAdventurers)
	s.mux.HandleFunc("GET /api/v1/portraits/{file}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/webp")
		http.ServeFileFS(w, r, portraits, "portraits/"+r.PathValue("file"))
	})
	s.mux.HandleFunc("GET /api/v1/items/{file}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/webp")
		http.ServeFileFS(w, r, itemImages, "items/"+r.PathValue("file"))
	})
	s.mux.HandleFunc("GET /api/v1/menu", s.handleGetMenu)
	s.mux.HandleFunc("GET /api/v1/restock", s.handleGetRestock)
	s.mux.HandleFunc("POST /api/v1/orders", s.handlePurchaseItem)
	s.mux.HandleFunc("POST /api/v1/adventurers/{id}/loot", s.handleCreditLoot)
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		s.logger.Error("healthz ping failed", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unhealthy"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleListAdventurers(w http.ResponseWriter, r *http.Request) {
	adventurers, err := s.store.ListAdventurers(r.Context())
	if err != nil {
		s.logger.Error("list adventurers failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, adventurers)
}

func (s *Server) handleGetMenu(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListAvailableMenu(r.Context())
	if err != nil {
		s.logger.Error("get menu failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleGetRestock(w http.ResponseWriter, r *http.Request) {
	if s.restock == nil {
		writeJSON(w, http.StatusOK, restock.Status{Enabled: false})
		return
	}
	status, err := s.restock.Status(r.Context())
	if err != nil {
		s.logger.Error("check warehouse status failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		writeRawJSON(w, http.StatusInternalServerError, []byte(`{"code":"internal_error"}`))
		return
	}
	writeRawJSON(w, status, data)
}

func writeRawJSON(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, store.ErrorBody{Code: code})
}

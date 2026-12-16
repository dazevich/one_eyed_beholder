package restock

import (
	"context"
	"log/slog"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/azevich/one_eyed_beholder/backend/internal/metrics"
	"github.com/azevich/one_eyed_beholder/backend/internal/store"
)

// Config holds settings for the background warehouse restock worker.
type Config struct {
	Enabled  bool
	Interval time.Duration
	Store    store.RestockConfig
}

// DefaultConfig returns sensible defaults (every 30s, 1-3 random items, +1..+4 units, max 10).
func DefaultConfig() Config {
	return Config{
		Enabled:  true,
		Interval: 30 * time.Second,
		Store: store.RestockConfig{
			MinItems: 1,
			MaxItems: 3,
			MinAdd:   1,
			MaxAdd:   4,
			MaxStock: 10,
		},
	}
}

// ConfigFromEnv loads restock configuration from environment variables, falling back to defaults.
func ConfigFromEnv(logger *slog.Logger) Config {
	cfg := DefaultConfig()

	if v := strings.TrimSpace(os.Getenv("RESTOCK_ENABLED")); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.Enabled = b
		} else if logger != nil {
			logger.Warn("invalid RESTOCK_ENABLED, using default", "value", v)
		}
	}

	if v := strings.TrimSpace(os.Getenv("RESTOCK_INTERVAL")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			cfg.Interval = d
		} else if logger != nil {
			logger.Warn("invalid RESTOCK_INTERVAL, using default", "value", v)
		}
	}

	parsePositiveInt := func(envKey string, target *int) {
		if v := strings.TrimSpace(os.Getenv(envKey)); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				*target = n
			} else if logger != nil {
				logger.Warn("invalid env int, using default", "key", envKey, "value", v)
			}
		}
	}

	parsePositiveInt("RESTOCK_MIN_ITEMS", &cfg.Store.MinItems)
	parsePositiveInt("RESTOCK_MAX_ITEMS", &cfg.Store.MaxItems)
	parsePositiveInt("RESTOCK_MIN_ADD", &cfg.Store.MinAdd)
	parsePositiveInt("RESTOCK_MAX_ADD", &cfg.Store.MaxAdd)
	parsePositiveInt("RESTOCK_MAX_STOCK", &cfg.Store.MaxStock)

	if cfg.Store.MaxItems < cfg.Store.MinItems {
		cfg.Store.MaxItems = cfg.Store.MinItems
	}
	if cfg.Store.MaxAdd < cfg.Store.MinAdd {
		cfg.Store.MaxAdd = cfg.Store.MinAdd
	}

	return cfg
}

// Event describes the most recent restock that added at least one item.
type Event struct {
	ID    int64                 `json:"id"`
	At    time.Time             `json:"at"`
	Items []store.RestockedItem `json:"items"`
}

// Status is returned by GET /api/v1/restock so clients can show a countdown and notification.
type Status struct {
	Enabled       bool       `json:"enabled"`
	IntervalSec   int        `json:"interval_sec"`
	NextRestockAt *time.Time `json:"next_restock_at,omitempty"`
	MaxStock      int        `json:"-"`
	Full          bool       `json:"full"`
	LastRestock   *Event     `json:"last_restock,omitempty"`
}

type restocker interface {
	Restock(ctx context.Context, cfg store.RestockConfig, rng *rand.Rand) ([]store.RestockedItem, bool, error)
}

// Worker periodically replenishes random items in the tavern warehouse.
type Worker struct {
	store   restocker
	metrics *metrics.Recorder
	logger  *slog.Logger
	cfg     Config

	mu        sync.RWMutex
	runMu     sync.Mutex
	rng       *rand.Rand
	nextAt    *time.Time
	lastEvent *Event
	seq       int64
}

func NewWorker(st restocker, rec *metrics.Recorder, logger *slog.Logger, cfg Config) *Worker {
	if logger == nil {
		logger = slog.Default()
	}
	return &Worker{
		store:   st,
		metrics: rec,
		logger:  logger,
		cfg:     cfg,
		rng:     rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// Start launches the periodic restock loop in a background goroutine until ctx is canceled.
func (w *Worker) Start(ctx context.Context) {
	if !w.cfg.Enabled || w.cfg.Interval <= 0 {
		w.logger.Info("warehouse restock worker disabled")
		return
	}

	w.setNextAt(time.Now().UTC().Add(w.cfg.Interval))
	w.logger.Info("warehouse restock worker started",
		"interval", w.cfg.Interval.String(),
		"min_items", w.cfg.Store.MinItems,
		"max_items", w.cfg.Store.MaxItems,
		"min_add", w.cfg.Store.MinAdd,
		"max_add", w.cfg.Store.MaxAdd,
		"max_stock", w.cfg.Store.MaxStock,
	)

	go func() {
		ticker := time.NewTicker(w.cfg.Interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				w.logger.Info("warehouse restock worker stopped")
				return
			case <-ticker.C:
				w.RunOnce(ctx)
				w.setNextAt(time.Now().UTC().Add(w.cfg.Interval))
			}
		}
	}()
}

// RunOnce executes a single restock cycle and updates status/metrics if items were added.
func (w *Worker) RunOnce(ctx context.Context) ([]store.RestockedItem, error) {
	w.runMu.Lock()
	defer w.runMu.Unlock()

	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	items, acquired, err := w.store.Restock(runCtx, w.cfg.Store, w.rng)
	if err != nil {
		w.logger.Error("warehouse restock failed", "err", err)
		return nil, err
	}
	if !acquired {
		w.logger.Debug("warehouse restock skipped: lock held by another instance")
		return nil, nil
	}
	if len(items) == 0 {
		w.logger.Debug("warehouse restock skipped: all items at max stock")
		return nil, nil
	}

	totalAdded := 0
	for _, item := range items {
		totalAdded += item.Added
	}

	w.mu.Lock()
	w.seq++
	copied := make([]store.RestockedItem, len(items))
	copy(copied, items)
	w.lastEvent = &Event{
		ID:    w.seq,
		At:    time.Now().UTC(),
		Items: copied,
	}
	w.mu.Unlock()

	w.metrics.IncRestock(totalAdded)
	w.logger.Info("warehouse restocked", "items_count", len(items), "units_added", totalAdded, "items", items)
	return items, nil
}

// Status returns a thread-safe snapshot of the restock schedule and last restock event.
func (w *Worker) Status() Status {
	w.mu.RLock()
	defer w.mu.RUnlock()

	st := Status{
		Enabled:     w.cfg.Enabled,
		MaxStock:    w.cfg.Store.MaxStock,
		IntervalSec: int(w.cfg.Interval / time.Second),
	}
	if w.nextAt != nil {
		t := *w.nextAt
		st.NextRestockAt = &t
	}
	if w.lastEvent != nil {
		ev := *w.lastEvent
		ev.Items = make([]store.RestockedItem, len(w.lastEvent.Items))
		copy(ev.Items, w.lastEvent.Items)
		st.LastRestock = &ev
	}
	return st
}

func (w *Worker) setNextAt(t time.Time) {
	w.mu.Lock()
	w.nextAt = &t
	w.mu.Unlock()
}

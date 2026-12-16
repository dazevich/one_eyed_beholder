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
		if d, err := time.ParseDuration(v); err == nil && d >= time.Microsecond {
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

// Status is returned by GET /api/v1/restock so clients can show a countdown and notification.
type Status struct {
	Enabled       bool                `json:"enabled"`
	IntervalSec   int                 `json:"interval_sec"`
	NextRestockAt *time.Time          `json:"next_restock_at,omitempty"`
	Full          bool                `json:"full"`
	LastRestock   *store.RestockEvent `json:"last_restock,omitempty"`
}

type restocker interface {
	Restock(ctx context.Context, cfg store.RestockConfig, interval time.Duration, rng *rand.Rand) ([]store.RestockedItem, time.Duration, error)
	RestockStatus(context.Context, int) (*time.Time, *store.RestockEvent, bool, error)
}

// Worker periodically replenishes random items in the tavern warehouse.
type Worker struct {
	store   restocker
	metrics *metrics.Recorder
	logger  *slog.Logger
	cfg     Config

	runMu sync.Mutex
	rng   *rand.Rand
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
	if !w.cfg.Enabled || w.cfg.Interval < time.Microsecond {
		w.logger.Info("warehouse restock worker disabled")
		return
	}

	delay := w.runOnce(ctx)
	go func() {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				timer.Reset(w.runOnce(ctx))
			}
		}
	}()
}

func (w *Worker) runOnce(ctx context.Context) time.Duration {
	w.runMu.Lock()
	defer w.runMu.Unlock()
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	items, delay, err := w.store.Restock(runCtx, w.cfg.Store, w.cfg.Interval, w.rng)
	if err != nil {
		w.logger.Error("warehouse restock failed", "err", err)
		return min(w.cfg.Interval, time.Second)
	}
	if len(items) > 0 {
		total := 0
		for _, item := range items {
			total += item.Added
		}
		w.metrics.IncRestock(total)
		w.logger.Info("warehouse restocked", "units_added", total, "items", items)
	}
	return delay
}

func (w *Worker) Status(ctx context.Context) (Status, error) {
	st := Status{Enabled: w.cfg.Enabled, IntervalSec: int(w.cfg.Interval / time.Second)}
	if !st.Enabled {
		return st, nil
	}
	var err error
	st.NextRestockAt, st.LastRestock, st.Full, err = w.store.RestockStatus(ctx, w.cfg.Store.MaxStock)
	return st, err
}

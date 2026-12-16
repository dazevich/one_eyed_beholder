package restock

import (
	"context"
	"io"
	"log/slog"
	"math/rand"
	"sync"
	"testing"
	"time"

	"github.com/azevich/one_eyed_beholder/backend/internal/metrics"
	"github.com/azevich/one_eyed_beholder/backend/internal/store"
)

type fakeRestocker struct {
	mu       sync.Mutex
	calls    int
	results  [][]store.RestockedItem
	acquired bool
}

func (f *fakeRestocker) Restock(_ context.Context, _ store.RestockConfig, _ *rand.Rand) ([]store.RestockedItem, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	idx := f.calls
	f.calls++
	if !f.acquired {
		return nil, false, nil
	}
	if idx < len(f.results) {
		return f.results[idx], true, nil
	}
	return nil, true, nil
}

func TestWorkerRunOnceUpdatesStatusAndMetrics(t *testing.T) {
	fake := &fakeRestocker{
		acquired: true,
		results: [][]store.RestockedItem{
			{
				{ItemID: "potion-1", Name: "Зелье лечения", Added: 2, Stock: 4},
				{ItemID: "gear-3", Name: "Старый фонарь", Added: 3, Stock: 3},
			},
			{}, // all full -> should not bump event ID
		},
	}
	rec := metrics.NewRecorder()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	w := NewWorker(fake, rec, logger, DefaultConfig())

	items, err := w.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce error: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 restocked items, got %d", len(items))
	}

	st := w.Status()
	if !st.Enabled || st.IntervalSec != 30 || st.MaxStock != 10 {
		t.Fatalf("unexpected status header: %+v", st)
	}
	if st.LastRestock == nil || st.LastRestock.ID != 1 || len(st.LastRestock.Items) != 2 {
		t.Fatalf("unexpected last restock: %+v", st.LastRestock)
	}

	// Second run adds nothing -> last restock ID must remain 1.
	items2, err := w.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("second RunOnce error: %v", err)
	}
	if len(items2) != 0 {
		t.Fatalf("expected 0 items on full warehouse, got %d", len(items2))
	}
	st2 := w.Status()
	if st2.LastRestock == nil || st2.LastRestock.ID != 1 {
		t.Fatalf("expected last restock ID to stay 1, got %+v", st2.LastRestock)
	}
}

func TestWorkerStartTicksAndStopsOnCancel(t *testing.T) {
	fake := &fakeRestocker{
		acquired: true,
		results: [][]store.RestockedItem{
			{{ItemID: "gear-1", Name: "Факел", Added: 1, Stock: 1}},
		},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := DefaultConfig()
	cfg.Interval = 25 * time.Millisecond

	w := NewWorker(fake, nil, logger, cfg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	w.Start(ctx)
	if w.Status().NextRestockAt == nil {
		t.Fatal("expected NextRestockAt to be set immediately after Start")
	}

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if st := w.Status(); st.LastRestock != nil && st.LastRestock.ID == 1 {
			cancel()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("worker did not perform restock tick within deadline")
}

func TestConfigFromEnv(t *testing.T) {
	t.Setenv("RESTOCK_ENABLED", "false")
	t.Setenv("RESTOCK_INTERVAL", "45s")
	t.Setenv("RESTOCK_MIN_ITEMS", "2")
	t.Setenv("RESTOCK_MAX_ITEMS", "4")
	t.Setenv("RESTOCK_MIN_ADD", "2")
	t.Setenv("RESTOCK_MAX_ADD", "5")
	t.Setenv("RESTOCK_MAX_STOCK", "12")

	cfg := ConfigFromEnv(nil)
	if cfg.Enabled {
		t.Fatal("expected Enabled=false")
	}
	if cfg.Interval != 45*time.Second {
		t.Fatalf("expected Interval=45s, got %v", cfg.Interval)
	}
	if cfg.Store.MinItems != 2 || cfg.Store.MaxItems != 4 || cfg.Store.MinAdd != 2 || cfg.Store.MaxAdd != 5 || cfg.Store.MaxStock != 12 {
		t.Fatalf("unexpected store config: %+v", cfg.Store)
	}
}

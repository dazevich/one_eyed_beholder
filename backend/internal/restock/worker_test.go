package restock

import (
	"context"
	"io"
	"log/slog"
	"math/rand"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azevich/one_eyed_beholder/backend/internal/metrics"
	"github.com/azevich/one_eyed_beholder/backend/internal/store"
)

type fakeRestocker struct {
	calls chan struct{}
	items []store.RestockedItem
}

func (f *fakeRestocker) Restock(ctx context.Context, _ store.RestockConfig, interval time.Duration, _ *rand.Rand) ([]store.RestockedItem, time.Duration, error) {
	if f.calls != nil {
		select {
		case f.calls <- struct{}{}:
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		}
	}
	return f.items, interval, nil
}

func (f *fakeRestocker) RestockStatus(context.Context, int) (*time.Time, *store.RestockEvent, bool, error) {
	return nil, nil, false, nil
}

func TestWorkerCountsOnlySuccessfulDeliveries(t *testing.T) {
	fake := &fakeRestocker{items: []store.RestockedItem{{Added: 2}, {Added: 3}}}
	rec := metrics.NewRecorder()
	w := NewWorker(fake, rec, slog.New(slog.NewTextHandler(io.Discard, nil)), DefaultConfig())
	w.runOnce(t.Context())
	fake.items = nil
	w.runOnce(t.Context())
	response := httptest.NewRecorder()
	rec.Handler().ServeHTTP(response, httptest.NewRequest("GET", "/metrics", nil))
	for _, line := range []string{"tavern_restocks_total 1\n", "tavern_restocked_items_total 5\n"} {
		if !strings.Contains(response.Body.String(), line) {
			t.Fatalf("missing metric %q", line)
		}
	}
}

func TestWorkerStartTicksAndStopsOnCancel(t *testing.T) {
	fake := &fakeRestocker{calls: make(chan struct{}, 2)}
	cfg := DefaultConfig()
	cfg.Interval = 25 * time.Millisecond
	w := NewWorker(fake, nil, nil, cfg)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	w.Start(ctx)
	for range 2 {
		select {
		case <-fake.calls:
		case <-time.After(time.Second):
			t.Fatal("missing startup check or timer tick")
		}
	}
	cancel()
	select {
	case <-fake.calls:
		t.Fatal("worker continued after cancellation")
	case <-time.After(3 * cfg.Interval):
	}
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

package tests

import (
	"context"
	"encoding/json"
	"math/rand"
	"net/http"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/azevich/one_eyed_beholder/backend/internal/restock"
	"github.com/azevich/one_eyed_beholder/backend/internal/store"
)

func TestStoreRestockSubsetAndMaxStock(t *testing.T) {
	env := newTestEnv(t)

	env.seedItem("potion-1", "Зелье лечения", "potion", 7, 0)
	env.seedItem("scroll-1", "Свиток огненного шара", "scroll", 12, 0)
	env.seedItem("gear-1", "Факел", "gear", 7, 0)
	env.seedItem("gear-2", "Верёвка", "gear", 4, 10) // already at max_stock

	cfg := store.RestockConfig{
		MinItems: 1,
		MaxItems: 2,
		MinAdd:   1,
		MaxAdd:   4,
		MaxStock: 10,
	}
	rng := rand.New(rand.NewSource(42))

	scheduleDue(t, env)
	restocked, _, err := env.store.Restock(context.Background(), cfg, time.Minute, rng)
	if err != nil {
		t.Fatal(err)
	}
	if len(restocked) < cfg.MinItems || len(restocked) > cfg.MaxItems {
		t.Fatalf("expected between %d and %d restocked items, got %d", cfg.MinItems, cfg.MaxItems, len(restocked))
	}
	for _, item := range restocked {
		if item.ItemID == "gear-2" {
			t.Fatal("item already at max_stock must not be restocked")
		}
		if item.Added < cfg.MinAdd || item.Added > cfg.MaxAdd {
			t.Fatalf("unexpected added count for %s: %d", item.ItemID, item.Added)
		}
		if got := env.getItemStock(item.ItemID); got != item.Stock || got > cfg.MaxStock {
			t.Fatalf("unexpected persisted stock for %s: db=%d event=%d", item.ItemID, got, item.Stock)
		}
	}
}

func TestGetRestockEndpointDefaultDisabledInTests(t *testing.T) {
	env := newTestEnv(t)

	status, body := env.doRequest(http.MethodGet, "/api/v1/restock", nil)
	if status != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", status, string(body))
	}
	var res restock.Status
	if err := json.Unmarshal(body, &res); err != nil {
		t.Fatalf("decode restock status: %v", err)
	}
	if res.Enabled {
		t.Fatal("expected restock to be disabled when no worker is attached")
	}
}

func scheduleDue(t *testing.T, env *testEnv) {
	t.Helper()
	_, err := env.pool.Exec(t.Context(), "UPDATE restock_state SET next_at=now(), interval_us=$1", time.Minute.Microseconds())
	if err != nil {
		t.Fatal(err)
	}
}

func TestReplicasShareRestockDeadlineAndEvent(t *testing.T) {
	env := newTestEnv(t)
	env.seedItem("g", "Gear", "gear", 1, 0)
	cfg := restock.DefaultConfig()
	cfg.Interval = time.Minute
	cfg.Store.MaxAdd = 1
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	first := restock.NewWorker(env.store, nil, nil, cfg)
	first.Start(ctx)
	initial, err := first.Status(ctx)
	if err != nil || initial.NextRestockAt == nil || initial.LastRestock != nil {
		t.Fatalf("initial status %+v: %v", initial, err)
	}
	scheduleDue(t, env)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { restock.NewWorker(store.New(env.pool), nil, nil, cfg).Start(ctx) })
	}
	wg.Wait()
	late := restock.NewWorker(store.New(env.pool), nil, nil, cfg)
	late.Start(ctx)
	a, err := first.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	b, err := late.Status(ctx)
	if err != nil || !reflect.DeepEqual(a, b) || a.LastRestock == nil || a.LastRestock.ID != 1 {
		t.Fatalf("inconsistent status %+v %+v: %v", a, b, err)
	}
	if len(a.LastRestock.Items) != 1 || a.LastRestock.Items[0].Stock != 1 || env.getItemStock("g") != 1 {
		t.Fatalf("expected exactly one delivery, got %+v", a.LastRestock)
	}
	if _, err := env.pool.Exec(ctx, "UPDATE items SET stock=10"); err != nil {
		t.Fatal(err)
	}
	scheduleDue(t, env)
	restock.NewWorker(env.store, nil, nil, cfg).Start(ctx)
	full, err := first.Status(ctx)
	if err != nil || !full.Full || !reflect.DeepEqual(full.LastRestock, a.LastRestock) {
		t.Fatalf("full warehouse %+v: %v", full, err)
	}
}

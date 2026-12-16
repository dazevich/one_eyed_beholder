package tests

import (
	"context"
	"encoding/json"
	"math/rand"
	"net/http"
	"testing"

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

	restocked, acquired, err := env.store.Restock(context.Background(), cfg, rng)
	if err != nil {
		t.Fatalf("Restock error: %v", err)
	}
	if !acquired {
		t.Fatal("expected advisory lock to be acquired")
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

package tests

import (
	"net/http"
	"sync"
	"testing"

	"github.com/azevich/one_eyed_beholder/backend/internal/store"
)

func TestSCN_ORDER_RACE_STOCK(t *testing.T) {
	env := newTestEnv(t)
	env.seedAdventurer("hero-1", "Безымянный", "fighter", 20)
	env.seedAdventurer("hero-2", "Элара", "wizard", 20)
	env.seedItem("gear-1", "Факел", "gear", 7, 1)

	type result struct {
		heroID string
		status int
		body   []byte
	}

	requests := []struct {
		key    string
		heroID string
	}{
		{"race-stock-1", "hero-1"},
		{"race-stock-2", "hero-2"},
	}

	start := make(chan struct{})
	results := make([]result, len(requests))
	var wg sync.WaitGroup

	for i, req := range requests {
		wg.Add(1)
		go func(idx int, key, heroID string) {
			defer wg.Done()
			<-start
			status, body := env.postJSON("/api/v1/orders", map[string]any{
				"idempotency_key": key,
				"adventurer_id":   heroID,
				"item_id":         "gear-1",
				"quantity":        1,
			})
			results[idx] = result{heroID: heroID, status: status, body: body}
		}(i, req.key, req.heroID)
	}

	close(start)
	wg.Wait()

	var paidCount, outOfStockCount int
	var winnerHero, loserHero string
	for _, r := range results {
		switch r.status {
		case http.StatusOK:
			paidCount++
			winnerHero = r.heroID
			receipt := decodeReceipt(t, r.body)
			if receipt.Status != "paid" || receipt.TotalGP != 7 {
				t.Fatalf("unexpected receipt for %s: %+v", r.heroID, receipt)
			}
		case http.StatusConflict:
			if code := decodeErrorCode(t, r.body); code != "out_of_stock" {
				t.Fatalf("expected out_of_stock for %s, got %q", r.heroID, code)
			}
			outOfStockCount++
			loserHero = r.heroID
		default:
			t.Fatalf("unexpected status %d for %s: %s", r.status, r.heroID, string(r.body))
		}
	}

	if paidCount != 1 || outOfStockCount != 1 {
		t.Fatalf("expected 1 paid and 1 out_of_stock, got paid=%d out_of_stock=%d", paidCount, outOfStockCount)
	}
	if got := env.getItemStock("gear-1"); got != 0 {
		t.Fatalf("expected final stock 0, got %d", got)
	}
	if got := env.getAdventurerGold(winnerHero); got != 13 {
		t.Fatalf("expected winner %s balance 13, got %d", winnerHero, got)
	}
	if got := env.getAdventurerGold(loserHero); got != 20 {
		t.Fatalf("expected loser %s balance 20, got %d", loserHero, got)
	}
}

func TestSCN_ORDER_RACE_WALLET(t *testing.T) {
	env := newTestEnv(t)
	env.seedAdventurer("hero-1", "Безымянный", "fighter", 20)
	env.seedItem("item-a", "Меч", "gear", 15, 2)
	env.seedItem("item-b", "Щит", "gear", 15, 2)

	type result struct {
		itemID string
		status int
		body   []byte
	}

	requests := []struct {
		key    string
		itemID string
	}{
		{"race-wallet-1", "item-a"},
		{"race-wallet-2", "item-b"},
	}

	start := make(chan struct{})
	results := make([]result, len(requests))
	var wg sync.WaitGroup

	for i, req := range requests {
		wg.Add(1)
		go func(idx int, key, itemID string) {
			defer wg.Done()
			<-start
			status, body := env.postJSON("/api/v1/orders", map[string]any{
				"idempotency_key": key,
				"adventurer_id":   "hero-1",
				"item_id":         itemID,
				"quantity":        1,
			})
			results[idx] = result{itemID: itemID, status: status, body: body}
		}(i, req.key, req.itemID)
	}

	close(start)
	wg.Wait()

	var paidCount, noGoldCount int
	var paidItem, rejectedItem string
	for _, r := range results {
		switch r.status {
		case http.StatusOK:
			paidCount++
			paidItem = r.itemID
			receipt := decodeReceipt(t, r.body)
			if receipt.Status != "paid" || receipt.TotalGP != 15 {
				t.Fatalf("unexpected receipt for %s: %+v", r.itemID, receipt)
			}
		case http.StatusBadRequest:
			if code := decodeErrorCode(t, r.body); code != "not_enough_gold" {
				t.Fatalf("expected not_enough_gold for %s, got %q", r.itemID, code)
			}
			noGoldCount++
			rejectedItem = r.itemID
		default:
			t.Fatalf("unexpected status %d for %s: %s", r.status, r.itemID, string(r.body))
		}
	}

	if paidCount != 1 || noGoldCount != 1 {
		t.Fatalf("expected 1 paid and 1 not_enough_gold, got paid=%d no_gold=%d", paidCount, noGoldCount)
	}
	if got := env.getAdventurerGold("hero-1"); got != 5 {
		t.Fatalf("expected hero balance 5, got %d", got)
	}
	if got := env.getItemStock(paidItem); got != 1 {
		t.Fatalf("expected paid item %s stock 1, got %d", paidItem, got)
	}
	if got := env.getItemStock(rejectedItem); got != 2 {
		t.Fatalf("expected rejected item %s stock 2, got %d", rejectedItem, got)
	}
}

func TestConcurrentMigrations(t *testing.T) {
	pool := newTestPool(t)
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if err := store.RunMigrations(t.Context(), pool, true); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	var count int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM adventurers").Scan(&count); err != nil || count != 3 {
		t.Fatalf("seed count %d: %v", count, err)
	}
}

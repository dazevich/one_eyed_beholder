package tests

import (
	"net/http"
	"sync"
	"testing"
)

func TestSCN_ORDER_REPLAY(t *testing.T) {
	env := newTestEnv(t)
	env.seedAdventurer("hero-1", "Безымянный", "fighter", 20)
	env.seedItem("gear-1", "Факел", "gear", 7, 1)

	// First request purchases the last torch.
	s1, b1 := env.doRequest(http.MethodPost, "/api/v1/orders",
		[]byte(`{"idempotency_key":"order-replay-1","adventurer_id":"hero-1","item_id":"gear-1","quantity":1}`))
	if s1 != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", s1, string(b1))
	}
	r1 := decodeReceipt(t, b1)
	if r1.Status != "paid" || r1.TotalGP != 7 {
		t.Fatalf("unexpected receipt: %+v", r1)
	}

	// Exact replay with different JSON key order still returns stored receipt even though stock is now 0.
	s2, b2 := env.doRequest(http.MethodPost, "/api/v1/orders",
		[]byte(`{"quantity":1,"item_id":"gear-1","adventurer_id":"hero-1","idempotency_key":"order-replay-1"}`))
	if s2 != http.StatusOK {
		t.Fatalf("expected 200 on replay, got %d: %s", s2, string(b2))
	}
	r2 := decodeReceipt(t, b2)
	if r2 != r1 {
		t.Fatalf("replay receipt mismatch: got %+v, want %+v", r2, r1)
	}
	if got := env.getAdventurerGold("hero-1"); got != 13 {
		t.Fatalf("expected balance 13, got %d", got)
	}
	if got := env.getItemStock("gear-1"); got != 0 {
		t.Fatalf("expected stock 0, got %d", got)
	}

	// New key on sold-out torch returns 409 out_of_stock.
	s3, b3 := env.postJSON("/api/v1/orders", map[string]any{
		"idempotency_key": "order-replay-2",
		"adventurer_id":   "hero-1",
		"item_id":         "gear-1",
		"quantity":        1,
	})
	if s3 != http.StatusConflict || decodeErrorCode(t, b3) != "out_of_stock" {
		t.Fatalf("expected 409 out_of_stock for new key, got %d %s", s3, string(b3))
	}
}

func TestSCN_LOOT_REPLAY(t *testing.T) {
	env := newTestEnv(t)
	env.seedAdventurer("hero-3", "Векс", "rogue", 10)

	s1, b1 := env.postJSON("/api/v1/adventurers/hero-3/loot", map[string]any{
		"idempotency_key": "loot-replay-1",
		"gold_earned":     8,
	})
	if s1 != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", s1, string(b1))
	}
	r1 := decodeLootResult(t, b1)
	if r1.GoldPieces != 18 {
		t.Fatalf("expected 18 gp, got %+v", r1)
	}

	// Exact replay returns stored snapshot without crediting twice.
	s2, b2 := env.postJSON("/api/v1/adventurers/hero-3/loot", map[string]any{
		"idempotency_key": "loot-replay-1",
		"gold_earned":     8,
	})
	if s2 != http.StatusOK {
		t.Fatalf("expected 200 on replay, got %d: %s", s2, string(b2))
	}
	r2 := decodeLootResult(t, b2)
	if r2 != r1 {
		t.Fatalf("replay mismatch: got %+v, want %+v", r2, r1)
	}
	if got := env.getAdventurerGold("hero-3"); got != 18 {
		t.Fatalf("expected balance 18, got %d", got)
	}
}

func TestSCN_KEY_CONFLICT(t *testing.T) {
	env := newTestEnv(t)
	env.seedAdventurer("hero-3", "Векс", "rogue", 10)
	env.seedItem("potion-1", "Зелье лечения", "potion", 7, 5)

	// Credit 8 gp with key.
	s1, _ := env.postJSON("/api/v1/adventurers/hero-3/loot", map[string]any{
		"idempotency_key": "shared-key-1",
		"gold_earned":     8,
	})
	if s1 != http.StatusOK {
		t.Fatalf("expected 200, got %d", s1)
	}

	// Same key with different gold_earned (9 gp) -> 409 idempotency_conflict.
	s2, b2 := env.postJSON("/api/v1/adventurers/hero-3/loot", map[string]any{
		"idempotency_key": "shared-key-1",
		"gold_earned":     9,
	})
	if s2 != http.StatusConflict || decodeErrorCode(t, b2) != "idempotency_conflict" {
		t.Fatalf("expected 409 idempotency_conflict, got %d %s", s2, string(b2))
	}

	// Same key reused on /api/v1/orders (cross-operation conflict) -> 409 idempotency_conflict.
	s3, b3 := env.postJSON("/api/v1/orders", map[string]any{
		"idempotency_key": "shared-key-1",
		"adventurer_id":   "hero-3",
		"item_id":         "potion-1",
		"quantity":        1,
	})
	if s3 != http.StatusConflict || decodeErrorCode(t, b3) != "idempotency_conflict" {
		t.Fatalf("expected 409 idempotency_conflict across operations, got %d %s", s3, string(b3))
	}

	// Balance remained 18, and original replay still returns 18.
	if got := env.getAdventurerGold("hero-3"); got != 18 {
		t.Fatalf("expected balance 18, got %d", got)
	}
	s4, b4 := env.postJSON("/api/v1/adventurers/hero-3/loot", map[string]any{
		"idempotency_key": "shared-key-1",
		"gold_earned":     8,
	})
	if s4 != http.StatusOK || decodeLootResult(t, b4).GoldPieces != 18 {
		t.Fatalf("expected preserved original replay 18, got %d %s", s4, string(b4))
	}
}

func TestSCN_ORDER_REJECT_REPLAY(t *testing.T) {
	env := newTestEnv(t)
	env.seedAdventurer("hero-1", "Безымянный", "fighter", 5)
	env.seedItem("potion-1", "Зелье лечения", "potion", 7, 5)

	// Rejected due to not_enough_gold.
	s1, b1 := env.postJSON("/api/v1/orders", map[string]any{
		"idempotency_key": "rej-replay-1",
		"adventurer_id":   "hero-1",
		"item_id":         "potion-1",
		"quantity":        1,
	})
	if s1 != http.StatusBadRequest || decodeErrorCode(t, b1) != "not_enough_gold" {
		t.Fatalf("expected 400 not_enough_gold, got %d %s", s1, string(b1))
	}

	// Hero earns enough gold.
	sLoot, _ := env.postJSON("/api/v1/adventurers/hero-1/loot", map[string]any{
		"idempotency_key": "rej-replay-loot",
		"gold_earned":     10,
	})
	if sLoot != http.StatusOK {
		t.Fatalf("expected 200 loot, got %d", sLoot)
	}

	// Exact replay of the rejected order MUST still return 400 not_enough_gold.
	s2, b2 := env.postJSON("/api/v1/orders", map[string]any{
		"idempotency_key": "rej-replay-1",
		"adventurer_id":   "hero-1",
		"item_id":         "potion-1",
		"quantity":        1,
	})
	if s2 != http.StatusBadRequest || decodeErrorCode(t, b2) != "not_enough_gold" {
		t.Fatalf("expected replayed 400 not_enough_gold, got %d %s", s2, string(b2))
	}
	if got := env.getAdventurerGold("hero-1"); got != 15 {
		t.Fatalf("expected balance 15 unchanged, got %d", got)
	}
	if got := env.getItemStock("potion-1"); got != 5 {
		t.Fatalf("expected stock 5 unchanged, got %d", got)
	}

	// New key succeeds.
	s3, b3 := env.postJSON("/api/v1/orders", map[string]any{
		"idempotency_key": "rej-replay-new",
		"adventurer_id":   "hero-1",
		"item_id":         "potion-1",
		"quantity":        1,
	})
	if s3 != http.StatusOK || decodeReceipt(t, b3).TotalGP != 7 {
		t.Fatalf("expected 200 paid 7 gp with new key, got %d %s", s3, string(b3))
	}
}

func TestSCN_LOOT_RACE(t *testing.T) {
	env := newTestEnv(t)
	env.seedAdventurer("hero-3", "Векс", "rogue", 10)

	start := make(chan struct{})
	var wg sync.WaitGroup
	statuses := make([]int, 2)
	bodies := make([][]byte, 2)

	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			statuses[idx], bodies[idx] = env.postJSON("/api/v1/adventurers/hero-3/loot", map[string]any{
				"idempotency_key": "loot-race-same-key",
				"gold_earned":     8,
			})
		}(i)
	}

	close(start)
	wg.Wait()

	for i := 0; i < 2; i++ {
		if statuses[i] != http.StatusOK {
			t.Fatalf("request %d expected 200, got %d: %s", i, statuses[i], string(bodies[i]))
		}
		res := decodeLootResult(t, bodies[i])
		if res.AdventurerID != "hero-3" || res.GoldPieces != 18 {
			t.Fatalf("request %d expected 18 gp, got %+v", i, res)
		}
	}
	if got := env.getAdventurerGold("hero-3"); got != 18 {
		t.Fatalf("expected final balance 18, got %d", got)
	}
}

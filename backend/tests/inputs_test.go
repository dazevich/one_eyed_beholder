package tests

import (
	"net/http"
	"strings"
	"testing"
)

func TestSCN_LOOT_SUCCESS(t *testing.T) {
	env := newTestEnv(t)
	env.seedAdventurer("hero-3", "Векс", "rogue", 10)
	// Warehouse is intentionally empty (stock 0) to verify loot works regardless of menu.
	env.seedItem("gear-1", "Факел", "gear", 7, 0)

	status, body := env.postJSON("/api/v1/adventurers/hero-3/loot", map[string]any{
		"idempotency_key": "loot-001",
		"gold_earned":     8,
	})
	if status != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", status, string(body))
	}

	res := decodeLootResult(t, body)
	if res.AdventurerID != "hero-3" || res.GoldPieces != 18 {
		t.Fatalf("expected hero-3 with 18 gp, got %+v", res)
	}
	if got := env.getAdventurerGold("hero-3"); got != 18 {
		t.Fatalf("expected DB balance 18, got %d", got)
	}
	if got := env.getItemStock("gear-1"); got != 0 {
		t.Fatalf("expected stock unchanged (0), got %d", got)
	}
}

func TestSCN_INPUT_NON_INTEGER_OrdersAndLoot(t *testing.T) {
	env := newTestEnv(t)
	env.seedAdventurer("hero-1", "Безымянный", "fighter", 25)
	env.seedItem("potion-1", "Зелье лечения", "potion", 7, 5)

	invalidOrderBodies := []struct {
		name string
		body string
	}{
		{"wrong case", `{"idempotency_key":"x","adventurer_id":"hero-1","item_id":"potion-1","QUANTITY":1}`},
		{"null byte in ID", `{"idempotency_key":"x","adventurer_id":"hero-1","item_id":"potion-1\u0000","quantity":1}`},
		{"zero quantity", `{"idempotency_key":"k1","adventurer_id":"hero-1","item_id":"potion-1","quantity":0}`},
		{"negative quantity", `{"idempotency_key":"k2","adventurer_id":"hero-1","item_id":"potion-1","quantity":-1}`},
		{"float quantity 1.5", `{"idempotency_key":"k3","adventurer_id":"hero-1","item_id":"potion-1","quantity":1.5}`},
		{"float quantity 1.0", `{"idempotency_key":"k4","adventurer_id":"hero-1","item_id":"potion-1","quantity":1.0}`},
		{"string quantity", `{"idempotency_key":"k5","adventurer_id":"hero-1","item_id":"potion-1","quantity":"2"}`},
		{"missing field", `{"idempotency_key":"k6","adventurer_id":"hero-1","quantity":1}`},
		{"extra field", `{"idempotency_key":"k7","adventurer_id":"hero-1","item_id":"potion-1","quantity":1,"extra":true}`},
		{"empty key", `{"idempotency_key":"","adventurer_id":"hero-1","item_id":"potion-1","quantity":1}`},
		{"malformed json", `{"idempotency_key":`},
	}

	for _, tc := range invalidOrderBodies {
		t.Run("order/"+tc.name, func(t *testing.T) {
			status, body := env.doRequest(http.MethodPost, "/api/v1/orders", []byte(tc.body))
			if status != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", status, string(body))
			}
			if code := decodeErrorCode(t, body); code != "invalid_request" {
				t.Fatalf("expected invalid_request, got %q", code)
			}
		})
	}

	invalidLootBodies := []struct {
		name string
		body string
	}{
		{"balance overflow", `{"idempotency_key":"overflow","gold_earned":2147483647}`},
		{"wrong case", `{"idempotency_key":"y","GOLD_EARNED":1}`},
		{"duplicate", `{"idempotency_key":"y","gold_earned":1,"gold_earned":2}`},
		{"null byte in key", `{"idempotency_key":"a\u0000b","gold_earned":1}`},
		{"oversize key", `{"idempotency_key":"` + strings.Repeat("я", 65) + `","gold_earned":1}`},
		{"zero gold", `{"idempotency_key":"l1","gold_earned":0}`},
		{"negative gold", `{"idempotency_key":"l2","gold_earned":-1}`},
		{"float gold 1.5", `{"idempotency_key":"l3","gold_earned":1.5}`},
		{"float gold 2.0", `{"idempotency_key":"l4","gold_earned":2.0}`},
		{"string gold", `{"idempotency_key":"l5","gold_earned":"8"}`},
		{"missing gold", `{"idempotency_key":"l6"}`},
		{"extra field", `{"idempotency_key":"l7","gold_earned":8,"bonus":1}`},
		{"empty key", `{"idempotency_key":"","gold_earned":8}`},
	}

	for _, tc := range invalidLootBodies {
		t.Run("loot/"+tc.name, func(t *testing.T) {
			status, body := env.doRequest(http.MethodPost, "/api/v1/adventurers/hero-1/loot", []byte(tc.body))
			if status != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", status, string(body))
			}
			if code := decodeErrorCode(t, body); code != "invalid_request" {
				t.Fatalf("expected invalid_request, got %q", code)
			}
		})
	}

	// State must remain completely untouched.
	if got := env.getAdventurerGold("hero-1"); got != 25 {
		t.Fatalf("expected balance 25, got %d", got)
	}
	if got := env.getItemStock("potion-1"); got != 5 {
		t.Fatalf("expected stock 5, got %d", got)
	}
}

func TestLootNotFoundFreesKey(t *testing.T) {
	env := newTestEnv(t)

	status, body := env.postJSON("/api/v1/adventurers/unknown-hero/loot", map[string]any{
		"idempotency_key": "loot-404-key",
		"gold_earned":     5,
	})
	if status != http.StatusNotFound || decodeErrorCode(t, body) != "adventurer_not_found" {
		t.Fatalf("expected 404 adventurer_not_found, got %d %s", status, string(body))
	}

	// Same key works once adventurer exists.
	env.seedAdventurer("hero-1", "Безымянный", "fighter", 10)
	status, body = env.postJSON("/api/v1/adventurers/hero-1/loot", map[string]any{
		"idempotency_key": "loot-404-key",
		"gold_earned":     5,
	})
	if status != http.StatusOK {
		t.Fatalf("expected 200, got %d %s", status, string(body))
	}
}

func TestLargeOrderCannotCreditWallet(t *testing.T) {
	env := newTestEnv(t)
	const n = 1431655765
	env.seedAdventurer("h", "Hero", "wizard", 0)
	env.seedItem("g", "Gear", "gear", n, n)
	status, body := env.postJSON("/api/v1/orders", map[string]any{"idempotency_key": strings.Repeat("я", 64), "adventurer_id": "h", "item_id": "g", "quantity": n})
	if status != 400 || decodeErrorCode(t, body) != "not_enough_gold" || env.getAdventurerGold("h") != 0 || env.getItemStock("g") != n {
		t.Fatalf("unexpected result %d %s", status, body)
	}
}

package tests

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/azevich/one_eyed_beholder/backend/internal/store"
)

func TestSCN_HERO_SELECTION_ListAdventurers(t *testing.T) {
	env := newTestEnv(t)
	env.seedAdventurer("hero-1", "Безымянный", "fighter", 25)
	env.seedAdventurer("hero-2", "Элара", "wizard", 30)
	env.seedAdventurer("hero-3", "Векс", "rogue", 10)

	status, body := env.doRequest(http.MethodGet, "/api/v1/adventurers", nil)
	if status != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", status, string(body))
	}

	var list []store.Adventurer
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatalf("unmarshal adventurers: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("expected 3 adventurers, got %d", len(list))
	}
	if list[0].ID != "hero-1" || list[0].CharacterClass != "fighter" || list[0].GoldPieces != 25 {
		t.Fatalf("unexpected first adventurer: %+v", list[0])
	}
}

func TestSCN_MENU_AVAILABLE(t *testing.T) {
	env := newTestEnv(t)
	env.seedItem("gear-1", "Факел", "gear", 7, 0)
	env.seedItem("potion-1", "Зелье лечения", "potion", 7, 2)

	status, body := env.doRequest(http.MethodGet, "/api/v1/menu", nil)
	if status != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", status, string(body))
	}

	var items []store.MenuItem
	if err := json.Unmarshal(body, &items); err != nil {
		t.Fatalf("unmarshal menu: %v", err)
	}
	if len(items) != 1 || items[0].ID != "potion-1" || items[0].Stock != 2 {
		t.Fatalf("expected only potion-1 with stock 2, got %+v", items)
	}
}

func TestSCN_MENU_EMPTY(t *testing.T) {
	env := newTestEnv(t)
	env.seedItem("gear-1", "Факел", "gear", 7, 0)
	env.seedItem("potion-1", "Зелье лечения", "potion", 7, 0)

	status, body := env.doRequest(http.MethodGet, "/api/v1/menu", nil)
	if status != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", status, string(body))
	}
	if strings.TrimSpace(string(body)) != "[]" {
		t.Fatalf("expected empty JSON array [], got %q", string(body))
	}
}

func TestSCN_ORDER_DISCOUNT(t *testing.T) {
	env := newTestEnv(t)
	env.seedAdventurer("hero-1", "Безымянный", "fighter", 25)
	env.seedItem("potion-1", "Зелье лечения", "potion", 7, 5)

	status, body := env.postJSON("/api/v1/orders", map[string]any{
		"idempotency_key": "sale-discount-1",
		"adventurer_id":   "hero-1",
		"item_id":         "potion-1",
		"quantity":        3,
	})
	if status != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", status, string(body))
	}

	receipt := decodeReceipt(t, body)
	if receipt.Status != "paid" || receipt.TotalGP != 19 {
		t.Fatalf("expected paid 19 gp, got %+v", receipt)
	}
	if got := env.getAdventurerGold("hero-1"); got != 6 {
		t.Fatalf("expected balance 6, got %d", got)
	}
	if got := env.getItemStock("potion-1"); got != 2 {
		t.Fatalf("expected stock 2, got %d", got)
	}
}

func TestSCN_ORDER_NO_BULK(t *testing.T) {
	env := newTestEnv(t)
	env.seedAdventurer("hero-1", "Безымянный", "fighter", 14)
	env.seedItem("gear-1", "Факел", "gear", 7, 2)

	status, body := env.postJSON("/api/v1/orders", map[string]any{
		"idempotency_key": "sale-nobulk-1",
		"adventurer_id":   "hero-1",
		"item_id":         "gear-1",
		"quantity":        2,
	})
	if status != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", status, string(body))
	}

	receipt := decodeReceipt(t, body)
	if receipt.Status != "paid" || receipt.TotalGP != 14 {
		t.Fatalf("expected paid 14 gp, got %+v", receipt)
	}
	if got := env.getAdventurerGold("hero-1"); got != 0 {
		t.Fatalf("expected balance 0, got %d", got)
	}
	if got := env.getItemStock("gear-1"); got != 0 {
		t.Fatalf("expected stock 0, got %d", got)
	}

	// Sold-out item disappears from menu.
	menuStatus, menuBody := env.doRequest(http.MethodGet, "/api/v1/menu", nil)
	if menuStatus != http.StatusOK || strings.TrimSpace(string(menuBody)) != "[]" {
		t.Fatalf("expected empty menu after selling last item, got %d %s", menuStatus, string(menuBody))
	}
}

func TestSCN_ORDER_STOCK_FIRST(t *testing.T) {
	env := newTestEnv(t)
	env.seedAdventurer("hero-1", "Безымянный", "fighter", 0)
	env.seedItem("scroll-1", "Свиток огненного шара", "scroll", 12, 1)

	status, body := env.postJSON("/api/v1/orders", map[string]any{
		"idempotency_key": "sale-stock-first-1",
		"adventurer_id":   "hero-1",
		"item_id":         "scroll-1",
		"quantity":        2,
	})
	if status != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", status, string(body))
	}
	if code := decodeErrorCode(t, body); code != "out_of_stock" {
		t.Fatalf("expected out_of_stock, got %q", code)
	}
	if got := env.getAdventurerGold("hero-1"); got != 0 {
		t.Fatalf("expected balance unchanged (0), got %d", got)
	}
	if got := env.getItemStock("scroll-1"); got != 1 {
		t.Fatalf("expected stock unchanged (1), got %d", got)
	}
}

func TestSCN_ORDER_FIGHTER_SCROLL(t *testing.T) {
	env := newTestEnv(t)
	env.seedAdventurer("hero-1", "Безымянный", "fighter", 50)
	env.seedItem("scroll-1", "Свиток огненного шара", "scroll", 12, 3)

	status, body := env.postJSON("/api/v1/orders", map[string]any{
		"idempotency_key": "sale-fighter-scroll-1",
		"adventurer_id":   "hero-1",
		"item_id":         "scroll-1",
		"quantity":        1,
	})
	if status != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", status, string(body))
	}
	if code := decodeErrorCode(t, body); code != "cannot_read_magic" {
		t.Fatalf("expected cannot_read_magic, got %q", code)
	}
	if got := env.getAdventurerGold("hero-1"); got != 50 {
		t.Fatalf("expected balance unchanged (50), got %d", got)
	}
	if got := env.getItemStock("scroll-1"); got != 3 {
		t.Fatalf("expected stock unchanged (3), got %d", got)
	}
}

func TestSCN_ORDER_ROGUE_SCROLL(t *testing.T) {
	env := newTestEnv(t)
	env.seedAdventurer("hero-3", "Векс", "rogue", 0)
	env.seedItem("scroll-1", "Свиток огненного шара", "scroll", 12, 1)

	status, body := env.postJSON("/api/v1/orders", map[string]any{
		"idempotency_key": "sale-rogue-scroll-1",
		"adventurer_id":   "hero-3",
		"item_id":         "scroll-1",
		"quantity":        1,
	})
	if status != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", status, string(body))
	}
	if code := decodeErrorCode(t, body); code != "cannot_read_magic" {
		t.Fatalf("expected cannot_read_magic, got %q", code)
	}
	if got := env.getAdventurerGold("hero-3"); got != 0 {
		t.Fatalf("expected balance unchanged (0), got %d", got)
	}
	if got := env.getItemStock("scroll-1"); got != 1 {
		t.Fatalf("expected stock unchanged (1), got %d", got)
	}
}

func TestSCN_ORDER_WIZARD_SCROLL(t *testing.T) {
	env := newTestEnv(t)
	env.seedAdventurer("hero-2", "Элара", "wizard", 12)
	env.seedItem("scroll-1", "Свиток огненного шара", "scroll", 12, 2)

	status, body := env.postJSON("/api/v1/orders", map[string]any{
		"idempotency_key": "sale-wizard-scroll-1",
		"adventurer_id":   "hero-2",
		"item_id":         "scroll-1",
		"quantity":        1,
	})
	if status != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", status, string(body))
	}

	receipt := decodeReceipt(t, body)
	if receipt.Status != "paid" || receipt.TotalGP != 12 {
		t.Fatalf("expected paid 12 gp, got %+v", receipt)
	}
	if got := env.getAdventurerGold("hero-2"); got != 0 {
		t.Fatalf("expected balance 0, got %d", got)
	}
	if got := env.getItemStock("scroll-1"); got != 1 {
		t.Fatalf("expected stock 1, got %d", got)
	}
}

func TestSCN_ORDER_FUNDS(t *testing.T) {
	env := newTestEnv(t)
	env.seedAdventurer("hero-1", "Безымянный", "fighter", 18)
	env.seedItem("potion-1", "Зелье лечения", "potion", 7, 5)

	status, body := env.postJSON("/api/v1/orders", map[string]any{
		"idempotency_key": "sale-funds-1",
		"adventurer_id":   "hero-1",
		"item_id":         "potion-1",
		"quantity":        3,
	})
	if status != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", status, string(body))
	}
	if code := decodeErrorCode(t, body); code != "not_enough_gold" {
		t.Fatalf("expected not_enough_gold, got %q", code)
	}
	if got := env.getAdventurerGold("hero-1"); got != 18 {
		t.Fatalf("expected balance unchanged (18), got %d", got)
	}
	if got := env.getItemStock("potion-1"); got != 5 {
		t.Fatalf("expected stock unchanged (5), got %d", got)
	}
}

func TestOrderNotFoundFreesKey(t *testing.T) {
	env := newTestEnv(t)
	env.seedAdventurer("hero-1", "Безымянный", "fighter", 25)

	// Missing adventurer -> 404 adventurer_not_found
	status, body := env.postJSON("/api/v1/orders", map[string]any{
		"idempotency_key": "missing-key-1",
		"adventurer_id":   "no-such-hero",
		"item_id":         "potion-1",
		"quantity":        1,
	})
	if status != http.StatusNotFound || decodeErrorCode(t, body) != "adventurer_not_found" {
		t.Fatalf("expected 404 adventurer_not_found, got %d %s", status, string(body))
	}

	// Same key can be reused because 404 rolled back; missing item -> 404 item_not_found
	status, body = env.postJSON("/api/v1/orders", map[string]any{
		"idempotency_key": "missing-key-1",
		"adventurer_id":   "hero-1",
		"item_id":         "no-such-item",
		"quantity":        1,
	})
	if status != http.StatusNotFound || decodeErrorCode(t, body) != "item_not_found" {
		t.Fatalf("expected 404 item_not_found, got %d %s", status, string(body))
	}

	// Same key succeeds once item exists
	env.seedItem("potion-1", "Зелье лечения", "potion", 7, 5)
	status, body = env.postJSON("/api/v1/orders", map[string]any{
		"idempotency_key": "missing-key-1",
		"adventurer_id":   "hero-1",
		"item_id":         "potion-1",
		"quantity":        1,
	})
	if status != http.StatusOK {
		t.Fatalf("expected 200 after previous 404 freed key, got %d %s", status, string(body))
	}
}

func TestMetrics_RUN03_SeparateCounters(t *testing.T) {
	env := newTestEnv(t)
	env.seedAdventurer("hero-1", "Безымянный", "fighter", 25)
	env.seedItem("potion-1", "Зелье лечения", "potion", 7, 5)
	env.seedItem("scroll-1", "Свиток", "scroll", 12, 2)

	// 1. Paid purchase
	s1, _ := env.postJSON("/api/v1/orders", map[string]any{
		"idempotency_key": "m-pay-1",
		"adventurer_id":   "hero-1",
		"item_id":         "potion-1",
		"quantity":        1,
	})
	if s1 != http.StatusOK {
		t.Fatalf("expected 200, got %d", s1)
	}

	// 2. Exact replay of that purchase (must increment replay ONLY, not payment)
	s2, _ := env.postJSON("/api/v1/orders", map[string]any{
		"idempotency_key": "m-pay-1",
		"adventurer_id":   "hero-1",
		"item_id":         "potion-1",
		"quantity":        1,
	})
	if s2 != http.StatusOK {
		t.Fatalf("expected 200 replay, got %d", s2)
	}

	// 3. Business rejection (fighter buying scroll)
	s3, _ := env.postJSON("/api/v1/orders", map[string]any{
		"idempotency_key": "m-rej-1",
		"adventurer_id":   "hero-1",
		"item_id":         "scroll-1",
		"quantity":        1,
	})
	if s3 != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", s3)
	}

	mStatus, mBody := env.doRequest(http.MethodGet, "/metrics", nil)
	if mStatus != http.StatusOK {
		t.Fatalf("expected 200 /metrics, got %d", mStatus)
	}
	metricsText := string(mBody)
	for _, want := range []string{
		"tavern_payments_total 1",
		`tavern_idempotency_replays_total{operation="order"} 1`,
		`tavern_business_rejections_total{code="cannot_read_magic"} 1`,
	} {
		if !strings.Contains(metricsText, want) {
			t.Fatalf("expected metric line %q in:\n%s", want, metricsText)
		}
	}
}

func TestAdventurerPortraits(t *testing.T) {
	env := newTestEnv(t)
	env.seedAdventurer("guest", "Гость", "wizard", 5)
	const url = "/api/v1/portraits/elara.webp"
	if _, err := env.pool.Exec(t.Context(), "UPDATE adventurers SET portrait_url = $1 WHERE id = 'guest'", url); err != nil {
		t.Fatal(err)
	}
	status, body := env.doRequest(http.MethodGet, "/api/v1/adventurers", nil)
	var heroes []store.Adventurer
	if status != 200 || json.Unmarshal(body, &heroes) != nil || len(heroes) != 1 ||
		heroes[0].PortraitURL == nil || *heroes[0].PortraitURL != url {
		t.Fatalf("unexpected roster: %s", body)
	}
	status, data := env.doRequest(http.MethodGet, *heroes[0].PortraitURL, nil)
	if status != 200 || len(data) < 12 || string(data[8:12]) != "WEBP" {
		t.Fatalf("invalid portrait at %s", url)
	}
}

func TestItemImages(t *testing.T) {
	env := newTestEnv(t)
	env.seedItem("potion-1", "Зелье лечения", "potion", 7, 5)
	const url = "/api/v1/items/healing-potion.webp"
	if _, err := env.pool.Exec(t.Context(), "UPDATE items SET image_url = $1 WHERE id = 'potion-1'", url); err != nil {
		t.Fatal(err)
	}
	status, body := env.doRequest(http.MethodGet, "/api/v1/menu", nil)
	var items []store.MenuItem
	if status != 200 || json.Unmarshal(body, &items) != nil || len(items) != 1 ||
		items[0].ImageURL == nil || *items[0].ImageURL != url {
		t.Fatalf("unexpected menu: %s", body)
	}
	status, data := env.doRequest(http.MethodGet, *items[0].ImageURL, nil)
	if status != 200 || len(data) < 12 || string(data[8:12]) != "WEBP" {
		t.Fatalf("invalid item image at %s", url)
	}
}

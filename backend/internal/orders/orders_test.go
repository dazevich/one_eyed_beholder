package orders

import (
	"net/http"
	"testing"

	"github.com/azevich/one_eyed_beholder/backend/internal/store"
)

func TestCalculateTotal(t *testing.T) {
	tests := []struct {
		name     string
		price    int
		qty      int
		expected int64
	}{
		{"single item", 7, 1, 7},
		{"two items no bulk", 7, 2, 14},
		{"three potions 7 gp ceil(18.9)=19", 7, 3, 19},
		{"three items exact discount 30*0.9=27", 10, 3, 27},
		{"four items 1 gp ceil(3.6)=4", 1, 4, 4},
		{"max int32 inputs", 2147483647, 2147483647, 4150517412719178549},
		{"zero price", 0, 5, 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CalculateTotal(tc.price, tc.qty); got != tc.expected {
				t.Fatalf("CalculateTotal(%d, %d) = %d, want %d", tc.price, tc.qty, got, tc.expected)
			}
		})
	}
}

func TestEvaluateOrderPriority(t *testing.T) {
	fighter := store.Adventurer{ID: "h1", CharacterClass: "fighter", GoldPieces: 0}
	scroll := store.MenuItem{ID: "s1", Category: "scroll", PriceGP: 12, Stock: 1}

	// Stock check beats class and wallet checks.
	_, status, code := Evaluate(fighter, scroll, 2)
	if status != http.StatusConflict || code != CodeOutOfStock {
		t.Fatalf("expected 409 out_of_stock, got %d %s", status, code)
	}

	// Class check beats wallet check.
	_, status, code = Evaluate(fighter, scroll, 1)
	if status != http.StatusForbidden || code != CodeCannotReadMagic {
		t.Fatalf("expected 403 cannot_read_magic, got %d %s", status, code)
	}

	// Wallet check fails for wizard with insufficient gold.
	wizard := store.Adventurer{ID: "h2", CharacterClass: "wizard", GoldPieces: 11}
	_, status, code = Evaluate(wizard, scroll, 1)
	if status != http.StatusBadRequest || code != CodeNotEnoughGold {
		t.Fatalf("expected 400 not_enough_gold, got %d %s", status, code)
	}

	// Exact balance passes.
	wizard.GoldPieces = 12
	total, status, code := Evaluate(wizard, scroll, 1)
	if status != 0 || code != "" || total != 12 {
		t.Fatalf("expected success 12 gp, got total=%d status=%d code=%s", total, status, code)
	}
}

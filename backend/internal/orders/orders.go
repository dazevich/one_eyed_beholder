package orders

import (
	"net/http"

	"github.com/azevich/one_eyed_beholder/backend/internal/store"
)

const (
	CodeOutOfStock      = "out_of_stock"
	CodeCannotReadMagic = "cannot_read_magic"
	CodeNotEnoughGold   = "not_enough_gold"
)

// CalculateTotal computes the final price in gp for a single line item.
// Quantities 1-2 pay full price; 3+ get a 10% discount across the whole position,
// rounded up to the nearest integer gp once: ceil(base * 9 / 10).
func CalculateTotal(priceGP, quantity int) int64 {
	base := int64(priceGP) * int64(quantity)
	if quantity >= 3 {
		// Subtract the rounded-down discount to avoid overflowing base * 9.
		return base - base/10
	}
	return base
}

// Evaluate applies purchase rules in strict order:
// 1. Stock availability (409 out_of_stock)
// 2. Class restriction for scrolls (403 cannot_read_magic)
// 3. Price calculation with bulk discount
// 4. Wallet balance check (400 not_enough_gold)
func Evaluate(adv store.Adventurer, item store.MenuItem, quantity int) (totalGP int, rejectStatus int, rejectCode string) {
	if item.Stock < quantity {
		return 0, http.StatusConflict, CodeOutOfStock
	}
	if item.Category == "scroll" && adv.CharacterClass != "wizard" {
		return 0, http.StatusForbidden, CodeCannotReadMagic
	}
	total := CalculateTotal(item.PriceGP, quantity)
	if int64(adv.GoldPieces) < total {
		return 0, http.StatusBadRequest, CodeNotEnoughGold
	}
	return int(total), 0, ""
}

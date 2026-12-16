package store

import (
	"encoding/json"
	"errors"
)

var (
	ErrBalanceOverflow     = errors.New("balance_overflow")
	ErrAdventurerNotFound  = errors.New("adventurer_not_found")
	ErrItemNotFound        = errors.New("item_not_found")
	ErrIdempotencyConflict = errors.New("idempotency_conflict")
)

const (
	OperationOrder = "order"
	OperationLoot  = "loot"
)

type Adventurer struct {
	PortraitURL    *string `json:"portrait_url,omitempty"`
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	CharacterClass string  `json:"character_class"`
	GoldPieces     int     `json:"gold_pieces"`
}

type MenuItem struct {
	ImageURL *string `json:"image_url,omitempty"`
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Category string  `json:"category"`
	PriceGP  int     `json:"price_gp"`
	Stock    int     `json:"stock"`
}

type OrderParams struct {
	AdventurerID string `json:"adventurer_id"`
	ItemID       string `json:"item_id"`
	Quantity     int    `json:"quantity"`
}

type LootParams struct {
	AdventurerID string `json:"adventurer_id"`
	GoldEarned   int    `json:"gold_earned"`
}

type Receipt struct {
	Status  string `json:"status"`
	TotalGP int    `json:"total_gp"`
}

type LootResult struct {
	AdventurerID string `json:"adventurer_id"`
	GoldPieces   int    `json:"gold_pieces"`
}

type ErrorBody struct {
	Code string `json:"code"`
}

// OperationOutcome represents the finalized HTTP outcome of a mutating operation.
type OperationOutcome struct {
	StatusCode int
	Body       json.RawMessage
	Replayed   bool
	// BusinessRejected is true for non-replayed domain rejections (out_of_stock, cannot_read_magic, not_enough_gold).
	BusinessRejected bool
}

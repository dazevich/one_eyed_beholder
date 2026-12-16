package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// OrderEvaluator evaluates business rules for an order inside an active transaction.
// It returns either a total_gp to charge (errCode == "") or a business rejection (httpStatus, errCode).
type OrderEvaluator func(adv Adventurer, item MenuItem, quantity int) (totalGP int, rejectStatus int, rejectCode string)

// ProcessOrder executes a purchase atomically with idempotency and row-level locks.
// Lock acquisition order: idempotency_key (advisory) -> adventurer -> item.
func (s *Store) ProcessOrder(ctx context.Context, key string, params OrderParams, evaluate OrderEvaluator) (OperationOutcome, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return OperationOutcome{}, fmt.Errorf("begin order tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	// 1. Acquire transaction-scoped advisory lock on the idempotency key.
	if err := lockIdempotencyKey(ctx, tx, key); err != nil {
		return OperationOutcome{}, err
	}

	// 2. Check existing idempotency record.
	outcome, found, err := checkIdempotency(ctx, tx, key, OperationOrder, params)
	if err != nil {
		return OperationOutcome{}, err
	}
	if found {
		if err := tx.Commit(ctx); err != nil {
			return OperationOutcome{}, fmt.Errorf("commit replay tx: %w", err)
		}
		return outcome, nil
	}

	// 3. Lock adventurer row.
	var adv Adventurer
	err = tx.QueryRow(ctx, `
		SELECT id, name, character_class, gold_pieces
		FROM adventurers
		WHERE id = $1
		FOR UPDATE
	`, params.AdventurerID).Scan(&adv.ID, &adv.Name, &adv.CharacterClass, &adv.GoldPieces)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return OperationOutcome{}, ErrAdventurerNotFound
		}
		return OperationOutcome{}, fmt.Errorf("lock adventurer: %w", err)
	}

	// 4. Lock item row.
	var item MenuItem
	err = tx.QueryRow(ctx, `
		SELECT id, name, category, price_gp, stock
		FROM items
		WHERE id = $1
		FOR UPDATE
	`, params.ItemID).Scan(&item.ID, &item.Name, &item.Category, &item.PriceGP, &item.Stock)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return OperationOutcome{}, ErrItemNotFound
		}
		return OperationOutcome{}, fmt.Errorf("lock item: %w", err)
	}

	reqJSON, err := json.Marshal(params)
	if err != nil {
		return OperationOutcome{}, fmt.Errorf("marshal order params: %w", err)
	}

	// 5. Evaluate business rules in strict order.
	totalGP, rejectStatus, rejectCode := evaluate(adv, item, params.Quantity)
	if rejectCode != "" {
		respJSON, err := json.Marshal(ErrorBody{Code: rejectCode})
		if err != nil {
			return OperationOutcome{}, fmt.Errorf("marshal rejection body: %w", err)
		}
		if err := insertIdempotencyRecord(ctx, tx, key, OperationOrder, reqJSON, rejectStatus, respJSON); err != nil {
			return OperationOutcome{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return OperationOutcome{}, fmt.Errorf("commit business rejection tx: %w", err)
		}
		return OperationOutcome{
			StatusCode:       rejectStatus,
			Body:             respJSON,
			Replayed:         false,
			BusinessRejected: true,
		}, nil
	}

	// 6. Atomically update adventurer balance, item stock, and save receipt.
	if _, err := tx.Exec(ctx, `
		UPDATE adventurers
		SET gold_pieces = gold_pieces - $1
		WHERE id = $2
	`, totalGP, adv.ID); err != nil {
		return OperationOutcome{}, fmt.Errorf("debit adventurer gold: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE items
		SET stock = stock - $1
		WHERE id = $2
	`, params.Quantity, item.ID); err != nil {
		return OperationOutcome{}, fmt.Errorf("decrement item stock: %w", err)
	}

	respJSON, err := json.Marshal(Receipt{
		Status:  "paid",
		TotalGP: totalGP,
	})
	if err != nil {
		return OperationOutcome{}, fmt.Errorf("marshal receipt: %w", err)
	}

	if err := insertIdempotencyRecord(ctx, tx, key, OperationOrder, reqJSON, 200, respJSON); err != nil {
		return OperationOutcome{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return OperationOutcome{}, fmt.Errorf("commit order tx: %w", err)
	}

	return OperationOutcome{
		StatusCode: 200,
		Body:       respJSON,
		Replayed:   false,
	}, nil
}

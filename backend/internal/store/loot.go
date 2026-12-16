package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ProcessLoot credits gold to an adventurer atomically with idempotency.
// Lock acquisition order: idempotency_key (advisory) -> adventurer.
func (s *Store) ProcessLoot(ctx context.Context, key string, params LootParams) (OperationOutcome, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return OperationOutcome{}, fmt.Errorf("begin loot tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	// 1. Acquire transaction-scoped advisory lock on the idempotency key.
	if err := lockIdempotencyKey(ctx, tx, key); err != nil {
		return OperationOutcome{}, err
	}

	// 2. Check existing idempotency record.
	outcome, found, err := checkIdempotency(ctx, tx, key, OperationLoot, params)
	if err != nil {
		return OperationOutcome{}, err
	}
	if found {
		if err := tx.Commit(ctx); err != nil {
			return OperationOutcome{}, fmt.Errorf("commit loot replay tx: %w", err)
		}
		return outcome, nil
	}

	// 3. Lock adventurer row and credit gold.
	var newBalance int
	err = tx.QueryRow(ctx, `
		UPDATE adventurers
		SET gold_pieces = gold_pieces + $1
		WHERE id = $2
		RETURNING gold_pieces
	`, params.GoldEarned, params.AdventurerID).Scan(&newBalance)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return OperationOutcome{}, ErrAdventurerNotFound
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22003" { // numeric_value_out_of_range
			return OperationOutcome{}, ErrBalanceOverflow
		}
		return OperationOutcome{}, fmt.Errorf("credit adventurer gold: %w", err)
	}

	reqJSON, err := json.Marshal(params)
	if err != nil {
		return OperationOutcome{}, fmt.Errorf("marshal loot params: %w", err)
	}

	respJSON, err := json.Marshal(LootResult{
		AdventurerID: params.AdventurerID,
		GoldPieces:   newBalance,
	})
	if err != nil {
		return OperationOutcome{}, fmt.Errorf("marshal loot result: %w", err)
	}

	if err := insertIdempotencyRecord(ctx, tx, key, OperationLoot, reqJSON, 200, respJSON); err != nil {
		return OperationOutcome{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return OperationOutcome{}, fmt.Errorf("commit loot tx: %w", err)
	}

	return OperationOutcome{
		StatusCode: 200,
		Body:       respJSON,
		Replayed:   false,
	}, nil
}

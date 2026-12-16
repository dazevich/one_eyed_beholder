package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// OrderEvaluator evaluates business rules for an order inside an active transaction.
// It returns either a total_gp to charge (errCode == "") or a business rejection (httpStatus, errCode).
type OrderEvaluator func(adv Adventurer, item MenuItem, quantity int) (totalGP int, rejectStatus int, rejectCode string)

type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func (s *Store) ListAdventurers(ctx context.Context) ([]Adventurer, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, character_class, gold_pieces, portrait_url
		FROM adventurers
		ORDER BY id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("query adventurers: %w", err)
	}
	defer rows.Close()

	result := make([]Adventurer, 0)
	for rows.Next() {
		var a Adventurer
		if err := rows.Scan(&a.ID, &a.Name, &a.CharacterClass, &a.GoldPieces, &a.PortraitURL); err != nil {
			return nil, fmt.Errorf("scan adventurer: %w", err)
		}
		result = append(result, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate adventurers: %w", err)
	}
	return result, nil
}

func (s *Store) ListAvailableMenu(ctx context.Context) ([]MenuItem, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, category, price_gp, stock
		FROM items
		WHERE stock > 0
		ORDER BY id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("query menu: %w", err)
	}
	defer rows.Close()

	result := make([]MenuItem, 0)
	for rows.Next() {
		var item MenuItem
		if err := rows.Scan(&item.ID, &item.Name, &item.Category, &item.PriceGP, &item.Stock); err != nil {
			return nil, fmt.Errorf("scan menu item: %w", err)
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate menu: %w", err)
	}
	return result, nil
}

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
	outcome, found, err := checkIdempotencyOrder(ctx, tx, key, params)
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
	outcome, found, err := checkIdempotencyLoot(ctx, tx, key, params)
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

func lockIdempotencyKey(ctx context.Context, tx pgx.Tx, key string) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, key); err != nil {
		return fmt.Errorf("lock idempotency key: %w", err)
	}
	return nil
}

func checkIdempotencyOrder(ctx context.Context, tx pgx.Tx, key string, incoming OrderParams) (OperationOutcome, bool, error) {
	var (
		op         string
		reqData    []byte
		respStatus int
		respBody   []byte
	)
	err := tx.QueryRow(ctx, `
		SELECT operation, request_data, response_status, response_body
		FROM idempotency_records
		WHERE idempotency_key = $1
	`, key).Scan(&op, &reqData, &respStatus, &respBody)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return OperationOutcome{}, false, nil
		}
		return OperationOutcome{}, false, fmt.Errorf("lookup idempotency key: %w", err)
	}

	if op != OperationOrder {
		return OperationOutcome{}, false, ErrIdempotencyConflict
	}

	var stored OrderParams
	if err := json.Unmarshal(reqData, &stored); err != nil {
		return OperationOutcome{}, false, fmt.Errorf("unmarshal stored order params: %w", err)
	}
	if stored != incoming {
		return OperationOutcome{}, false, ErrIdempotencyConflict
	}

	return OperationOutcome{
		StatusCode: respStatus,
		Body:       json.RawMessage(respBody),
		Replayed:   true,
	}, true, nil
}

func checkIdempotencyLoot(ctx context.Context, tx pgx.Tx, key string, incoming LootParams) (OperationOutcome, bool, error) {
	var (
		op         string
		reqData    []byte
		respStatus int
		respBody   []byte
	)
	err := tx.QueryRow(ctx, `
		SELECT operation, request_data, response_status, response_body
		FROM idempotency_records
		WHERE idempotency_key = $1
	`, key).Scan(&op, &reqData, &respStatus, &respBody)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return OperationOutcome{}, false, nil
		}
		return OperationOutcome{}, false, fmt.Errorf("lookup idempotency key: %w", err)
	}

	if op != OperationLoot {
		return OperationOutcome{}, false, ErrIdempotencyConflict
	}

	var stored LootParams
	if err := json.Unmarshal(reqData, &stored); err != nil {
		return OperationOutcome{}, false, fmt.Errorf("unmarshal stored loot params: %w", err)
	}
	if stored != incoming {
		return OperationOutcome{}, false, ErrIdempotencyConflict
	}

	return OperationOutcome{
		StatusCode: respStatus,
		Body:       json.RawMessage(respBody),
		Replayed:   true,
	}, true, nil
}

func insertIdempotencyRecord(ctx context.Context, tx pgx.Tx, key, operation string, reqJSON []byte, status int, respJSON []byte) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO idempotency_records (idempotency_key, operation, request_data, response_status, response_body)
		VALUES ($1, $2, $3::jsonb, $4, $5::jsonb)
	`, key, operation, reqJSON, status, respJSON)
	if err != nil {
		return fmt.Errorf("insert idempotency record: %w", err)
	}
	return nil
}

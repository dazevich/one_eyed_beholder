package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

func lockIdempotencyKey(ctx context.Context, tx pgx.Tx, key string) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, key); err != nil {
		return fmt.Errorf("lock idempotency key: %w", err)
	}
	return nil
}

func checkIdempotency[T comparable](ctx context.Context, tx pgx.Tx, key, operation string, incoming T) (OperationOutcome, bool, error) {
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

	if op != operation {
		return OperationOutcome{}, false, ErrIdempotencyConflict
	}

	var stored T
	if err := json.Unmarshal(reqData, &stored); err != nil {
		return OperationOutcome{}, false, fmt.Errorf("unmarshal stored %s params: %w", operation, err)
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

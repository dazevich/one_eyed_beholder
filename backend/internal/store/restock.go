package store

import (
	"context"
	"fmt"
	"math/rand"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

// RestockConfig controls random warehouse replenishment bounds.
type RestockConfig struct {
	MinItems int
	MaxItems int
	MinAdd   int
	MaxAdd   int
	MaxStock int
}

// RestockedItem describes a single item whose stock was increased during a restock.
type RestockedItem struct {
	ItemID string `json:"item_id"`
	Name   string `json:"name"`
	Added  int    `json:"added"`
	Stock  int    `json:"stock"`
}

type RestockEvent struct {
	ID    int64           `json:"id"`
	At    time.Time       `json:"at"`
	Items []RestockedItem `json:"items"`
}

// Restock checks the shared deadline under a row lock. Even staggered workers
// observe the deadline advanced by the previous commit. Return the delay to
// the next check using the database clock.
func (s *Store) Restock(ctx context.Context, cfg RestockConfig, interval time.Duration, rng *rand.Rand) ([]RestockedItem, time.Duration, error) {
	if interval < time.Microsecond || cfg.MaxStock <= 0 || cfg.MinItems <= 0 || cfg.MaxItems < cfg.MinItems || cfg.MinAdd <= 0 || cfg.MaxAdd < cfg.MinAdd {
		return nil, 0, fmt.Errorf("invalid restock config: %+v, interval %v", cfg, interval)
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback(ctx)

	var sameInterval bool
	var waitUS int64
	err = tx.QueryRow(ctx, `
        SELECT interval_us IS NOT DISTINCT FROM $1,
               COALESCE((EXTRACT(EPOCH FROM next_at - clock_timestamp()) * 1000000)::bigint, 0)
        FROM restock_state WHERE singleton FOR UPDATE
    `, interval.Microseconds()).Scan(&sameInterval, &waitUS)
	if err != nil {
		return nil, 0, fmt.Errorf("read restock deadline: %w", err)
	}
	if sameInterval && waitUS > 0 {
		return nil, time.Duration(waitUS) * time.Microsecond, nil
	}

	// On first startup or interval change, schedule a full interval before delivery.
	var items []RestockedItem
	if sameInterval {
		items, err = replenish(ctx, tx, cfg, rng)
		if err != nil {
			return nil, 0, err
		}
	}
	_, err = tx.Exec(ctx, `
        UPDATE restock_state
        SET interval_us = $1, next_at = clock_timestamp() + $1::bigint * interval '1 microsecond',
            event_id = event_id + CASE WHEN $2 THEN 1 ELSE 0 END,
            event_at = CASE WHEN $2 THEN clock_timestamp() ELSE event_at END,
            event_items = CASE WHEN $2 THEN $3::jsonb ELSE event_items END
        WHERE singleton
    `, interval.Microseconds(), len(items) > 0, items)
	if err != nil {
		return nil, 0, fmt.Errorf("advance restock deadline: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, 0, err
	}
	return items, interval, nil
}

func replenish(ctx context.Context, tx pgx.Tx, cfg RestockConfig, rng *rand.Rand) ([]RestockedItem, error) {
	// Lock candidate items in deterministic id ASC order to prevent deadlocks with ProcessOrder.
	rows, err := tx.Query(ctx, `
		SELECT id, name, stock
		FROM items
		WHERE stock < $1
		ORDER BY id ASC
		FOR UPDATE
	`, cfg.MaxStock)
	if err != nil {
		return nil, fmt.Errorf("query restock candidates: %w", err)
	}
	defer rows.Close()

	type candidate struct {
		id    string
		name  string
		stock int
	}
	candidates := make([]candidate, 0)
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.id, &c.name, &c.stock); err != nil {
			return nil, fmt.Errorf("scan restock candidate: %w", err)
		}
		candidates = append(candidates, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate restock candidates: %w", err)
	}

	if len(candidates) == 0 {
		return nil, nil
	}

	maxPick := cfg.MaxItems
	if maxPick > len(candidates) {
		maxPick = len(candidates)
	}
	minPick := cfg.MinItems
	if minPick > maxPick {
		minPick = maxPick
	}

	pickCount := minPick
	if maxPick > minPick {
		pickCount += rng.Intn(maxPick - minPick + 1)
	}

	rng.Shuffle(len(candidates), func(i, j int) {
		candidates[i], candidates[j] = candidates[j], candidates[i]
	})
	selected := candidates[:pickCount]

	// Keep update order deterministic by ID.
	sort.Slice(selected, func(i, j int) bool {
		return selected[i].id < selected[j].id
	})

	restocked := make([]RestockedItem, 0, len(selected))
	for _, c := range selected {
		add := cfg.MinAdd
		if cfg.MaxAdd > cfg.MinAdd {
			add += rng.Intn(cfg.MaxAdd - cfg.MinAdd + 1)
		}
		room := cfg.MaxStock - c.stock
		if add > room {
			add = room
		}
		if add <= 0 {
			continue
		}

		newStock := c.stock + add
		if _, err := tx.Exec(ctx, `
			UPDATE items
			SET stock = $1
			WHERE id = $2
		`, newStock, c.id); err != nil {
			return nil, fmt.Errorf("update item stock %s: %w", c.id, err)
		}

		restocked = append(restocked, RestockedItem{
			ItemID: c.id,
			Name:   c.name,
			Added:  add,
			Stock:  newStock,
		})
	}

	return restocked, nil
}

// Read schedule, event and stock from one consistent snapshot, including sold-out items.
func (s *Store) RestockStatus(ctx context.Context, maxStock int) (*time.Time, *RestockEvent, bool, error) {
	var next, at *time.Time
	var event RestockEvent
	var full bool
	err := s.pool.QueryRow(ctx, `
        SELECT next_at, event_id, event_at, event_items,
               (SELECT COALESCE(MIN(stock) >= $1, false) FROM items)
        FROM restock_state WHERE singleton
    `, maxStock).Scan(&next, &event.ID, &at, &event.Items, &full)
	if err != nil {
		return nil, nil, false, err
	}
	if at == nil {
		return next, nil, full, nil
	}
	event.At = *at
	return next, &event, full, nil
}

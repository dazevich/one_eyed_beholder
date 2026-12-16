package store

import (
	"context"
	"fmt"
	"math/rand"
	"sort"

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

// Restock randomly replenishes a subset of items whose stock is below cfg.MaxStock.
// It uses a non-blocking transaction advisory lock so concurrent replicas don't double-restock.
// Returns (restockedItems, acquiredLock, err).
func (s *Store) Restock(ctx context.Context, cfg RestockConfig, rng *rand.Rand) ([]RestockedItem, bool, error) {
	if cfg.MaxStock <= 0 || cfg.MinItems <= 0 || cfg.MaxItems < cfg.MinItems || cfg.MinAdd <= 0 || cfg.MaxAdd < cfg.MinAdd {
		return nil, false, fmt.Errorf("invalid restock config: %+v", cfg)
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return nil, false, fmt.Errorf("begin restock tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var locked bool
	if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended($1, 0))`, "tavern:restock").Scan(&locked); err != nil {
		return nil, false, fmt.Errorf("try restock lock: %w", err)
	}
	if !locked {
		return nil, false, nil
	}

	// Lock candidate items in deterministic id ASC order to prevent deadlocks with ProcessOrder.
	rows, err := tx.Query(ctx, `
		SELECT id, name, stock
		FROM items
		WHERE stock < $1
		ORDER BY id ASC
		FOR UPDATE
	`, cfg.MaxStock)
	if err != nil {
		return nil, true, fmt.Errorf("query restock candidates: %w", err)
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
			return nil, true, fmt.Errorf("scan restock candidate: %w", err)
		}
		candidates = append(candidates, c)
	}
	if err := rows.Err(); err != nil {
		return nil, true, fmt.Errorf("iterate restock candidates: %w", err)
	}

	if len(candidates) == 0 {
		if err := tx.Commit(ctx); err != nil {
			return nil, true, fmt.Errorf("commit empty restock tx: %w", err)
		}
		return nil, true, nil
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
			return nil, true, fmt.Errorf("update item stock %s: %w", c.id, err)
		}

		restocked = append(restocked, RestockedItem{
			ItemID: c.id,
			Name:   c.name,
			Added:  add,
			Stock:  newStock,
		})
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, true, fmt.Errorf("commit restock tx: %w", err)
	}
	return restocked, true, nil
}

// WarehouseFull includes sold-out items omitted from the public menu.
func (s *Store) WarehouseFull(ctx context.Context, maxStock int) (bool, error) {
	var full bool
	err := s.pool.QueryRow(ctx, "SELECT COALESCE(MIN(stock) >= $1, false) FROM items", maxStock).Scan(&full)
	return full, err
}

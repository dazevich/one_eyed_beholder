package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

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
		SELECT id, name, category, price_gp, stock, image_url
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
		if err := rows.Scan(&item.ID, &item.Name, &item.Category, &item.PriceGP, &item.Stock, &item.ImageURL); err != nil {
			return nil, fmt.Errorf("scan menu item: %w", err)
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate menu: %w", err)
	}
	return result, nil
}

package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/azevich/one_eyed_beholder/backend/internal/httpapi"
	"github.com/azevich/one_eyed_beholder/backend/internal/metrics"
	"github.com/azevich/one_eyed_beholder/backend/internal/store"
	"github.com/jackc/pgx/v5/pgxpool"
)

type testEnv struct {
	t       *testing.T
	pool    *pgxpool.Pool
	store   *store.Store
	metrics *metrics.Recorder
	server  *httptest.Server
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL or DATABASE_URL is not set")
	}

	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse test database url: %v", err)
	}
	cfg.MaxConns = 16

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("connect test database: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := store.RunMigrations(ctx, pool, false); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	// Clean all tables so every test starts with its own explicit fixture data.
	if _, err := pool.Exec(ctx, `TRUNCATE TABLE idempotency_records, items, adventurers RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("truncate tables: %v", err)
	}

	st := store.New(pool)
	rec := metrics.NewRecorder()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httptest.NewServer(httpapi.NewServer(st, rec, logger))
	t.Cleanup(srv.Close)

	return &testEnv{
		t:       t,
		pool:    pool,
		store:   st,
		metrics: rec,
		server:  srv,
	}
}

func (e *testEnv) seedAdventurer(id, name, class string, gold int) {
	e.t.Helper()
	_, err := e.pool.Exec(context.Background(), `
		INSERT INTO adventurers (id, name, character_class, gold_pieces)
		VALUES ($1, $2, $3, $4)
	`, id, name, class, gold)
	if err != nil {
		e.t.Fatalf("seed adventurer %s: %v", id, err)
	}
}

func (e *testEnv) seedItem(id, name, category string, priceGP, stock int) {
	e.t.Helper()
	_, err := e.pool.Exec(context.Background(), `
		INSERT INTO items (id, name, category, price_gp, stock)
		VALUES ($1, $2, $3, $4, $5)
	`, id, name, category, priceGP, stock)
	if err != nil {
		e.t.Fatalf("seed item %s: %v", id, err)
	}
}

func (e *testEnv) getAdventurerGold(id string) int {
	e.t.Helper()
	var gold int
	err := e.pool.QueryRow(context.Background(), `SELECT gold_pieces FROM adventurers WHERE id = $1`, id).Scan(&gold)
	if err != nil {
		e.t.Fatalf("query adventurer gold %s: %v", id, err)
	}
	return gold
}

func (e *testEnv) getItemStock(id string) int {
	e.t.Helper()
	var stock int
	err := e.pool.QueryRow(context.Background(), `SELECT stock FROM items WHERE id = $1`, id).Scan(&stock)
	if err != nil {
		e.t.Fatalf("query item stock %s: %v", id, err)
	}
	return stock
}

func (e *testEnv) doRequest(method, path string, rawBody []byte) (int, []byte) {
	e.t.Helper()
	var bodyReader io.Reader
	if rawBody != nil {
		bodyReader = bytes.NewReader(rawBody)
	}
	req, err := http.NewRequest(method, e.server.URL+path, bodyReader)
	if err != nil {
		e.t.Fatalf("new request %s %s: %v", method, path, err)
	}
	if rawBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatalf("do request %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatalf("read response body: %v", err)
	}
	return resp.StatusCode, data
}

func (e *testEnv) postJSON(path string, payload any) (int, []byte) {
	e.t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		e.t.Fatalf("marshal payload: %v", err)
	}
	return e.doRequest(http.MethodPost, path, raw)
}

func decodeErrorCode(t *testing.T, body []byte) string {
	t.Helper()
	var errBody store.ErrorBody
	if err := json.Unmarshal(body, &errBody); err != nil {
		t.Fatalf("decode error body %q: %v", string(body), err)
	}
	return errBody.Code
}

func decodeReceipt(t *testing.T, body []byte) store.Receipt {
	t.Helper()
	var r store.Receipt
	if err := json.Unmarshal(body, &r); err != nil {
		t.Fatalf("decode receipt %q: %v", string(body), err)
	}
	return r
}

func decodeLootResult(t *testing.T, body []byte) store.LootResult {
	t.Helper()
	var r store.LootResult
	if err := json.Unmarshal(body, &r); err != nil {
		t.Fatalf("decode loot result %q: %v", string(body), err)
	}
	return r
}

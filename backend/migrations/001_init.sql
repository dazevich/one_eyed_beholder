-- 001_init.sql: Core schema for One-Eyed Beholder Tavern Cashier

CREATE TABLE IF NOT EXISTS adventurers (
    id TEXT PRIMARY KEY CHECK (length(id) > 0),
    name TEXT NOT NULL CHECK (length(name) > 0),
    character_class TEXT NOT NULL CHECK (character_class IN ('fighter', 'wizard', 'rogue')),
    gold_pieces INTEGER NOT NULL CHECK (gold_pieces >= 0)
);

CREATE TABLE IF NOT EXISTS items (
    id TEXT PRIMARY KEY CHECK (length(id) > 0),
    name TEXT NOT NULL CHECK (length(name) > 0),
    category TEXT NOT NULL CHECK (category IN ('potion', 'scroll', 'gear')),
    price_gp INTEGER NOT NULL CHECK (price_gp >= 0),
    stock INTEGER NOT NULL CHECK (stock >= 0)
);

CREATE TABLE IF NOT EXISTS idempotency_records (
    idempotency_key TEXT PRIMARY KEY CHECK (length(idempotency_key) > 0),
    operation TEXT NOT NULL CHECK (operation IN ('order', 'loot')),
    request_data JSONB NOT NULL,
    response_status INTEGER NOT NULL,
    response_body JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

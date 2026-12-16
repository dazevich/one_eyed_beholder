CREATE TABLE restock_state (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    interval_us bigint CHECK (interval_us > 0),
    next_at timestamptz,
    event_id bigint NOT NULL DEFAULT 0,
    event_at timestamptz,
    event_items jsonb
);
INSERT INTO restock_state DEFAULT VALUES;

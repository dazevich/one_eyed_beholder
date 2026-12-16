-- 002_seed.sql: Demo data covering all adventurer classes, item categories,
-- bulk discount purchase (3 potions x 7 gp = 19 gp), scroll restriction for fighter,
-- and loot credit scenario (10 gp + 8 gp = 18 gp).

INSERT INTO adventurers (id, name, character_class, gold_pieces) VALUES
    ('hero-1', 'Бран', 'fighter', 25),
    ('hero-2', 'Элара', 'wizard', 30),
    ('hero-3', 'Векс', 'rogue', 10)
ON CONFLICT (id) DO NOTHING;

INSERT INTO items (id, name, category, price_gp, stock) VALUES
    ('potion-1', 'Зелье лечения', 'potion', 7, 5),
    ('scroll-1', 'Свиток огненного шара', 'scroll', 12, 3),
    ('gear-1', 'Факел', 'gear', 7, 2),
    ('gear-2', 'Верёвка (50 футов)', 'gear', 4, 6),
    ('gear-3', 'Старый фонарь', 'gear', 5, 0)
ON CONFLICT (id) DO NOTHING;

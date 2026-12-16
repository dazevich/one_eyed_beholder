UPDATE adventurers AS a
SET portrait_url = p.url
FROM (VALUES
    ('hero-1', '/api/v1/portraits/bran.webp'),
    ('hero-2', '/api/v1/portraits/elara.webp'),
    ('hero-3', '/api/v1/portraits/vex.webp')
) AS p(id, url)
WHERE a.id = p.id;

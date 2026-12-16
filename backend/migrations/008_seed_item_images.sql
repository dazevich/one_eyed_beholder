UPDATE items AS i
SET image_url = img.url
FROM (VALUES
    ('potion-1', '/api/v1/items/healing-potion.webp'),
    ('scroll-1', '/api/v1/items/fire-scroll.webp'),
    ('gear-1', '/api/v1/items/torch.webp'),
    ('gear-2', '/api/v1/items/rope.webp'),
    ('gear-3', '/api/v1/items/lantern.webp')
) AS img(id, url)
WHERE i.id = img.id;

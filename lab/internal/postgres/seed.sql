INSERT INTO equipments (id, interval)
SELECT 'psa-' || lpad(n::text, 2, '0'),
       CASE n WHEN 3 THEN '3s' WHEN 4 THEN '10s' WHEN 6 THEN '8s' WHEN 7 THEN '2s' ELSE '5s' END
FROM generate_series(1, 15) AS n
WHERE NOT EXISTS (SELECT 1 FROM equipments);

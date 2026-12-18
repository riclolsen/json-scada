-- TimescaleDB only. Last P-anchored snapshot per populated UTC minute.
-- Keep the last row intact, including invalid readings. Empty minutes are absent.
CREATE VIEW models.transformer_1min AS
SELECT DISTINCT ON (asset_id, time_bucket(interval '1 minute', time))
       asset_id, time_bucket(interval '1 minute', time) AS bucket_start,
       time AS sample_time, q_time, mw, mvar, mva, invalid
FROM models.transformer_history
ORDER BY asset_id, time_bucket(interval '1 minute', time), time DESC;

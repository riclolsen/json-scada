-- Example only. Requires an existing models schema and verified MW/MVAr bindings.
-- Replace sample mappings and the illustrative five-minute freshness limit.
CREATE VIEW models.transformer_bindings AS
SELECT * FROM (VALUES
    ('SE01_TR01', 'SE01_TR01_P', 'SE01_TR01_Q'),
    ('SE02_TR01', 'SE02_TR01_P', 'SE02_TR01_Q')
) AS b(asset_id, p_tag, q_tag);

CREATE VIEW models.transformer_realtime AS
WITH readings AS (
    SELECT b.*, p.time_tag AS p_time, q.time_tag AS q_time,
           CASE WHEN p.json_data->>'invalid' = 'false'
                     AND jsonb_typeof(p.json_data->'value') = 'number'
                     AND p.time_tag BETWEEN CURRENT_TIMESTAMP(3) - interval '5 minutes' AND CURRENT_TIMESTAMP(3)
                THEN (p.json_data->>'value')::double precision END AS mw,
           CASE WHEN q.json_data->>'invalid' = 'false'
                     AND jsonb_typeof(q.json_data->'value') = 'number'
                     AND q.time_tag BETWEEN CURRENT_TIMESTAMP(3) - interval '5 minutes' AND CURRENT_TIMESTAMP(3)
                THEN (q.json_data->>'value')::double precision END AS mvar
    FROM models.transformer_bindings b
    LEFT JOIN public.realtime_data p ON p.tag = b.p_tag
    LEFT JOIN public.realtime_data q ON q.tag = b.q_tag
)
SELECT *, sqrt(mw * mw + mvar * mvar) AS mva,
       mw IS NULL OR mvar IS NULL AS invalid
FROM readings;

-- One row per P sample. Keep the newest Q at or before P within the age limit.
-- An invalid update supersedes any earlier valid reading.
CREATE VIEW models.transformer_history AS
WITH readings AS (
    SELECT b.*, p.time_tag AS time, q.time_tag AS q_time,
           p.flags AS p_flags, q.flags AS q_flags,
           CASE WHEN get_bit(p.flags, 0) = 0 THEN p.value END AS mw,
           CASE WHEN get_bit(q.flags, 0) = 0 THEN q.value END AS mvar
    FROM models.transformer_bindings b
    JOIN public.hist p ON p.tag = b.p_tag
    LEFT JOIN LATERAL (
        SELECT h.time_tag, h.flags, h.value
        FROM public.hist h
        WHERE h.tag = b.q_tag AND h.time_tag <= p.time_tag
          AND h.time_tag >= p.time_tag - interval '5 minutes'
        ORDER BY h.time_tag DESC LIMIT 1
    ) q ON true
)
SELECT *, sqrt(mw * mw + mvar * mvar) AS mva,
       mw IS NULL OR mvar IS NULL AS invalid
FROM readings;

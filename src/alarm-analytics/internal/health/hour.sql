-- The statistics of an hour for some analog points: tags $1, from $2 to $3.
-- Must give the same as Summarize in hour.go.
-- flags: 0x80 invalid, 0x40 source time invalid, 0x20 analog, 0x10 integrity.
WITH r AS (
  SELECT tag, value AS v, lag(value) OVER w AS p, lead(value) OVER w AS n,
         extract(epoch FROM time_tag - lag(time_tag) OVER w)::float8 AS a,
         extract(epoch FROM lead(time_tag) OVER w - time_tag)::float8 AS b,
         CASE WHEN (flags & B'01000000') = B'00000000'
              THEN extract(epoch FROM time_tag - time_tag_at_source)::float8 END AS late
  FROM hist
  WHERE tag = ANY($1) AND time_tag >= $2 AND time_tag < $3
    AND (flags & B'10110000') = B'00100000'
    AND value > '-Infinity' AND value < 'Infinity' -- NaN is above Infinity here
  WINDOW w AS (PARTITION BY tag ORDER BY time_tag)
), s AS (
  SELECT tag, count(*) AS samples, min(v) AS min, max(v) AS max, avg(v) AS avg,
         coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY abs(v - (p * b + n * a) / (a + b))), 0) AS noise,
         coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY abs(v - p)) FILTER (WHERE v <> p), 0) AS step,
         (array_agg(least(abs(v - p), abs(v - n)) ORDER BY least(abs(v - p), abs(v - n)) DESC)
            FILTER (WHERE (v - p) * (v - n) > 0 AND least(abs(v - p), abs(v - n)) > 5 * abs(n - p)))[1:100] AS peaks,
         count(late) AS timed,
         percentile_cont(0.5) WITHIN GROUP (ORDER BY late) AS clock,
         percentile_cont(0.9) WITHIN GROUP (ORDER BY late) - percentile_cont(0.1) WITHIN GROUP (ORDER BY late) AS spread
  FROM r
  GROUP BY tag
)
INSERT INTO analytics.signal_stats (tag, hour, samples, min, max, avg, noise, step, spikes, timed, clock_offset, clock_spread)
SELECT tag, $2, samples, min, max, avg, noise, step,
       (SELECT count(*) FROM unnest(peaks) x WHERE x > 10 * greatest(noise, step)), timed, clock, spread
FROM s
ON CONFLICT (tag, hour) DO UPDATE SET samples = excluded.samples, min = excluded.min, max = excluded.max,
  avg = excluded.avg, noise = excluded.noise, step = excluded.step, spikes = excluded.spikes,
  timed = excluded.timed, clock_offset = excluded.clock_offset, clock_spread = excluded.clock_spread

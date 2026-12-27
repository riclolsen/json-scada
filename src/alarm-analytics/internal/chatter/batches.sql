-- One row per point with changes to look at, from the hist rows after $1 and
-- up to $2. Must give the same as Aggregate in detector.go.
-- flags: 0x80 invalid, 0x20 analog, 0x10 integrity.
-- Never join or read hist twice here: without fresh statistics PostgreSQL can
-- choose a nested loop, which takes minutes with thousands of points.
WITH r AS (
  SELECT tag, time_tag, value, (flags & B'00100000') = B'00100000' AS analog,
         value - lag(value) OVER (PARTITION BY tag ORDER BY time_tag) AS step
  FROM hist
  WHERE time_tag > $1 AND time_tag <= $2
    AND (flags & B'10010000') = B'00000000'
), s AS (
  -- before: the step before, among those that are not zero
  SELECT *, lag(step) OVER (PARTITION BY tag, step <> 0 ORDER BY time_tag) AS before
  FROM r
)
SELECT tag, NOT bool_or(analog) AS digital,
       first(value, time_tag) AS first, last(value, time_tag) AS last,
       coalesce(first(step, time_tag) FILTER (WHERE step <> 0), 0) AS first_step,
       coalesce(last(step, time_tag) FILTER (WHERE step <> 0), 0) AS last_step,
       count(*) FILTER (WHERE step <> 0) AS changes,
       count(*) FILTER (WHERE step <> 0 AND sign(step) <> sign(before)) AS turns,
       max(time_tag) AS last_time
FROM s
GROUP BY tag

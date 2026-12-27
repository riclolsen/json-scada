-- Tables of the sensor health in the schema analytics, which sql/analytics.sql
-- makes. The service creates them at its first start.
CREATE TABLE IF NOT EXISTS analytics.signal_stats (
  tag text NOT NULL,
  hour timestamptz NOT NULL,
  samples integer NOT NULL,
  min float8 NOT NULL,
  max float8 NOT NULL,
  avg float8 NOT NULL,
  noise float8 NOT NULL,
  step float8 NOT NULL,
  spikes integer NOT NULL,
  timed integer NOT NULL,
  clock_offset float8,
  clock_spread float8,
  PRIMARY KEY (tag, hour)
);
COMMENT ON TABLE analytics.signal_stats IS 'Hourly statistics of the analog points, by the alarm-analytics service';
COMMENT ON COLUMN analytics.signal_stats.noise IS 'Median distance of a value from the line between its neighbours';
COMMENT ON COLUMN analytics.signal_stats.step IS 'Median change, without repeated values';
COMMENT ON COLUMN analytics.signal_stats.spikes IS 'Single values far from both neighbours';
COMMENT ON COLUMN analytics.signal_stats.timed IS 'Values with a source time';
COMMENT ON COLUMN analytics.signal_stats.clock_offset IS 'Median of the receive time less the source time, in seconds';
COMMENT ON COLUMN analytics.signal_stats.clock_spread IS 'Width of the middle 80% of that, in seconds';
SELECT create_hypertable('analytics.signal_stats', 'hour', chunk_time_interval => INTERVAL '7 days', if_not_exists => TRUE, create_default_indexes => FALSE);
DO $$ BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'grafana') THEN
    GRANT USAGE ON SCHEMA analytics TO grafana;
    GRANT SELECT ON analytics.signal_stats TO grafana;
  END IF;
END $$;
CREATE TABLE IF NOT EXISTS analytics.signal_hours (
  hour timestamptz PRIMARY KEY,
  points integer NOT NULL
);
COMMENT ON TABLE analytics.signal_hours IS 'Hours with complete statistics';
CREATE TABLE IF NOT EXISTS analytics.reference_stats (
  source text NOT NULL,
  item text NOT NULL,
  hour timestamptz NOT NULL,
  value float8 NOT NULL,
  tolerance float8 NOT NULL,
  part text NOT NULL,
  quantity text NOT NULL,
  PRIMARY KEY (source, item, hour)
);
COMMENT ON TABLE analytics.reference_stats IS 'Hourly differences between measurements and their references, by the alarm-analytics service';
COMMENT ON COLUMN analytics.reference_stats.source IS 'cim|<connection number>, or model|<schema>.<model>.<attribute>';
COMMENT ON COLUMN analytics.reference_stats.item IS 'Tag of the measurement, or asset of the model';
COMMENT ON COLUMN analytics.reference_stats.value IS 'Measured less estimated, or the attribute of the model';
COMMENT ON COLUMN analytics.reference_stats.tolerance IS 'Difference that does not matter';
COMMENT ON COLUMN analytics.reference_stats.part IS 'What is measured: several measurements can be of the same';
SELECT create_hypertable('analytics.reference_stats', 'hour', chunk_time_interval => INTERVAL '7 days', if_not_exists => TRUE, create_default_indexes => FALSE);
DO $$ BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'grafana') THEN
    GRANT SELECT ON analytics.reference_stats TO grafana;
  END IF;
END $$;

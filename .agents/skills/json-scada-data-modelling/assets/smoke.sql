-- psql in a disposable TimescaleDB database with empty JSON-SCADA tables only.
\set ON_ERROR_STOP on
BEGIN;
CREATE SCHEMA models;
\ir transformer.sql
\ir minute.sql
INSERT INTO public.realtime_data (tag, time_tag, json_data) VALUES
 ('SE01_TR01_P', now(), '{"value":3,"invalid":false}'),
 ('SE01_TR01_Q', now(), '{"value":4,"invalid":false}'),
 ('SE02_TR01_P', now() - interval '6 minutes', '{"value":9,"invalid":false}');
INSERT INTO public.hist (tag, time_tag, value, flags) VALUES
 ('SE01_TR01_Q','2026-01-01 00:00:00Z',4,B'01100000'),
 ('SE01_TR01_P','2026-01-01 00:05:00Z',3,B'00100000'),
 ('SE01_TR01_P','2026-01-01 00:05:01Z',3,B'00100000'),
 ('SE01_TR01_Q','2026-01-01 00:05:02Z',4,B'00100000'),
 ('SE01_TR01_Q','2026-01-01 00:05:03Z',4,B'10100000'),
 ('SE01_TR01_P','2026-01-01 00:05:04Z',3,B'00100000'),
 ('SE02_TR01_P','2026-01-01 00:05:00Z',3,B'00100000');
DO $$
BEGIN
 IF (SELECT count(*) FROM models.transformer_realtime WHERE mva = 5 AND NOT invalid) <> 1
 OR (SELECT count(*) FROM models.transformer_realtime WHERE invalid AND mw IS NULL AND mvar IS NULL) <> 1
 OR (SELECT count(*) FROM models.transformer_history) <> 4
 OR (SELECT count(*) FROM models.transformer_history WHERE mva = 5 AND NOT invalid) <> 1
 OR (SELECT count(*) FROM models.transformer_history WHERE invalid AND q_time IS NULL) <> 2
 OR (SELECT count(*) FROM models.transformer_1min WHERE invalid AND mva IS NULL) <> 2
 THEN RAISE EXCEPTION 'Unexpected transformer view results';
 END IF;
END $$;
ROLLBACK;

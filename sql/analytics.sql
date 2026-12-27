-- Schema of the sensor health (alarm-analytics service), for installations
-- made before it was in create_tables.sql. The service creates its tables.
-- psql -h 127.0.0.1 -U postgres -w -d json_scada -f analytics.sql

SET client_min_messages = warning; -- quiet when the schema exists
CREATE SCHEMA IF NOT EXISTS analytics AUTHORIZATION json_scada;
GRANT USAGE ON SCHEMA analytics TO grafana;

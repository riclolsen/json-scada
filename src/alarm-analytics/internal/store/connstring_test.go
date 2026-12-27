package store

import (
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestConnString(t *testing.T) {
	for _, k := range []string{"PGHOST", "PGHOSTADDR", "PGPORT", "PGDATABASE", "PGUSER", "PGPASSWORD", "PGSSLMODE"} {
		t.Setenv(k, "")
	}
	t.Setenv("PGPASSFILE", t.TempDir()+"/none")
	uri := "postgresql://u%40x:p%3A%20w@db.example:6000/hist?sslmode=disable"
	check := func(configured, host string, port uint16, database, user, password string) {
		t.Helper()
		s, err := connString(configured, os.Getenv)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := pgxpool.ParseConfig(s)
		if err != nil {
			t.Fatal(err)
		}
		c := cfg.ConnConfig
		if c.Host != host || c.Port != port || c.Database != database || c.User != user || c.Password != password {
			t.Errorf("got %s %d %s %s %q", c.Host, c.Port, c.Database, c.User, c.Password)
		}
	}
	check("", "127.0.0.1", 5432, "json_scada", "json_scada", "")
	check(uri, "db.example", 6000, "hist", "u@x", "p: w")
	t.Setenv("PGHOST", "other")
	t.Setenv("PGUSER", "env")
	t.Setenv("PGPASSWORD", "secret")
	check(uri, "other", 6000, "hist", "env", "secret")
	if _, err := connString("host=x password=y", os.Getenv); err == nil {
		t.Error("a keyword/value string was accepted")
	}
}

/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package store

import (
	"cmp"
	"errors"
	"net/url"
	"strings"
)

// connString builds the pgx connection string. Each field comes from the libpq
// PG* variable, else from the configured URI (postgresqlConnectionString of
// json-scada.json), else from the default. pgx would let the URI win over the
// variables, so what a variable sets is left out of the string, for pgx to
// read from the environment. Same rule as the Node.js components (pg-config.js).
func connString(configured string, getenv func(string) string) (string, error) {
	q := url.Values{}
	if configured = strings.TrimSpace(configured); configured != "" {
		u, err := url.Parse(configured)
		if err != nil || (u.Scheme != "postgresql" && u.Scheme != "postgres") {
			// the URI may hold a password: it is not repeated in the message
			return "", errors.New("postgresqlConnectionString is not a valid postgresql:// URI")
		}
		q = u.Query()
		set := func(key, value string) {
			if value != "" {
				q.Set(key, value)
			}
		}
		set("host", u.Hostname())
		set("port", u.Port())
		set("dbname", strings.TrimPrefix(u.Path, "/"))
		set("user", u.User.Username())
		password, _ := u.User.Password()
		set("password", password)
	}
	for key, env := range map[string]string{
		"port": "PGPORT", "dbname": "PGDATABASE", "user": "PGUSER", "password": "PGPASSWORD",
		"passfile": "PGPASSFILE", "sslmode": "PGSSLMODE", "sslrootcert": "PGSSLROOTCERT",
		"sslcert": "PGSSLCERT", "sslkey": "PGSSLKEY",
	} {
		if getenv(env) != "" {
			q.Del(key)
		} else if key == "dbname" || key == "user" {
			q.Set(key, cmp.Or(q.Get(key), "json_scada"))
		}
	}
	switch {
	case getenv("PGHOST") != "":
		q.Del("host")
	case getenv("PGHOSTADDR") != "": // pgx does not read it
		q.Set("host", getenv("PGHOSTADDR"))
	default:
		q.Set("host", cmp.Or(q.Get("host"), "127.0.0.1"))
	}
	// pgx reads "+" literally, as libpq does
	return "postgresql://?" + strings.ReplaceAll(q.Encode(), "+", "%20"), nil
}

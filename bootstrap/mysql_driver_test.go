// SPDX-License-Identifier: MIT
// Version: 1.0.0

package bootstrap

import (
	"testing"

	"go.laravel.com/db"
)

func TestMySQLURLsInterpolateParamsUnlessTheyChoose(t *testing.T) {
	cases := map[string]string{
		"mariadb://relay@127.0.0.1/agent_relay":        "mariadb://relay@127.0.0.1/agent_relay?interpolateParams=true",
		"mysql://relay@db/app?tls=true":                "mysql://relay@db/app?interpolateParams=true&tls=true",
		"mysql://relay@db/app?interpolateParams=false": "mysql://relay@db/app?interpolateParams=false",
	}
	for raw, want := range cases {
		got, err := withInterpolatedParams(raw)
		if err != nil || got != want {
			t.Fatalf("withInterpolatedParams(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
}

func TestTheInterpolatingDriverOpensWithoutConnecting(t *testing.T) {
	pool, dialect, err := newInterpolatingMySQLDriver().Open(db.Config{URL: "mariadb://relay@127.0.0.1:1/agent_relay"})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if dialect != db.MariaDB {
		t.Fatalf("dialect = %v, want MariaDB", dialect)
	}
}

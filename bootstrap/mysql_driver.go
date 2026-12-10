// SPDX-License-Identifier: MIT
// Version: 1.0.0

package bootstrap

import (
	"database/sql"
	"fmt"
	"net/url"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
)

// interpolateParamsOption is the go-sql-driver/mysql option that sends
// each query with its arguments inlined, escaped by the client, in one
// round trip. Without it every parameterised query is a server-side
// prepare, execute and close: three round trips and three statements.
const interpolateParamsOption = "interpolateParams"

// interpolatingMySQLDriver is the framework's MySQL and MariaDB driver
// with interpolateParams=true unless the DATABASE_URL already sets the
// option, so an operator can still turn it off with interpolateParams=false.
// The driver refuses interpolation with a multibyte charset that is not
// ASCII-safe; the default utf8mb4 is safe.
//
// Example: mariadb://relay@127.0.0.1/agent_relay opens as
// mariadb://relay@127.0.0.1/agent_relay?interpolateParams=true.
type interpolatingMySQLDriver struct {
	db.Driver
}

// newInterpolatingMySQLDriver wraps the framework's MySQL driver.
func newInterpolatingMySQLDriver() db.Driver {
	return interpolatingMySQLDriver{Driver: mysql.Driver}
}

// Open adds the interpolation option and opens the pool.
func (driver interpolatingMySQLDriver) Open(cfg db.Config) (*sql.DB, db.Dialect, error) {
	interpolated, err := withInterpolatedParams(cfg.URL)
	if err != nil {
		return nil, 0, err
	}
	cfg.URL = interpolated
	return driver.Driver.Open(cfg)
}

// withInterpolatedParams returns rawURL with interpolateParams=true added
// when the URL does not set the option itself. Errors never echo the URL,
// which holds the database password.
func withInterpolatedParams(rawURL string) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("db: the MySQL URL isn't valid")
	}
	query := parsed.Query()
	if !query.Has(interpolateParamsOption) {
		query.Set(interpolateParamsOption, "true")
		parsed.RawQuery = query.Encode()
	}
	return parsed.String(), nil
}

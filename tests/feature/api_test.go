// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"testing"

	laravel "go.laravel.com"

	"app/tests"
)

func TestTheAPIReportsLaravelsVersion(t *testing.T) {
	client := tests.NewTestClient(t)

	client.GetJSON("/api/version").AssertOK().AssertJSON(map[string]string{"laravel": laravel.Version})
}

// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"testing"

	"app/tests"
)

func TestTheWelcomePageRenders(t *testing.T) {
	client := tests.NewTestClient(t)

	client.Get("/").AssertOK().AssertInertia("Welcome")
}

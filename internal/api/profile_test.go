package api

import (
	"testing"

	"github.com/alecthomas/assert/v2"
)

func TestProfile_Get(t *testing.T) {
	client, err := NewClient("http://127.0.0.1:7890")
	if err != nil {
		// This one reads the live API, so it needs V2EX_TOKEN; on CI it is
		// skipped rather than failing for want of a secret.
		t.Skipf("live API test needs V2EX_TOKEN: %v", err)
	}

	result, err := NewProfile(client).Get()

	assert.NoError(t, err)
	assert.NotZero(t, result)
	assert.NotEqual(t, 0, result.ID)
	t.Logf("%+v", result)
}

package money

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMoneyJSONRoundTrips(t *testing.T) {
	t.Parallel()

	type state struct {
		Price Money `json:"price"`
	}

	for _, m := range []Money{New(3272650, "EUR"), New(-50, "BAM"), New(12, ""), {}} {
		data, err := json.Marshal(state{Price: m})
		require.NoError(t, err)

		var back state
		require.NoError(t, json.Unmarshal(data, &back))
		assert.Equal(t, m, back.Price, string(data))
	}

	data, err := json.Marshal(state{Price: New(3272650, "EUR")})
	require.NoError(t, err)
	assert.JSONEq(t, `{"price":"32726.50 EUR"}`, string(data))
}

func TestMoneyJSONReadsOldStates(t *testing.T) {
	t.Parallel()

	for _, in := range []string{`{}`, `null`} {
		m := New(1, "EUR")
		require.NoError(t, json.Unmarshal([]byte(in), &m))
		assert.Equal(t, Money{}, m, in)
	}

	var m Money
	require.ErrorIs(t, json.Unmarshal([]byte(`"1,5 EUR"`), &m), ErrDecimal)
	require.Error(t, json.Unmarshal([]byte(`12`), &m))
}

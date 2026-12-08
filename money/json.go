package money

import (
	"encoding/json"
	"fmt"
	"strings"
)

// MarshalJSON writes the amount as its String, "32726.50 EUR": an audit trail that keeps a record's
// state as JSON keeps its amounts (they were "{}"). An API answer still sends Float, not a Money.
func (m Money) MarshalJSON() ([]byte, error) { return json.Marshal(m.String()) }

// UnmarshalJSON reads what MarshalJSON writes. null and the "{}" that states written before it
// hold read as the zero Money.
func (m *Money) UnmarshalJSON(data []byte) error {
	text := strings.TrimSpace(string(data))
	if text == "null" || text == "{}" {
		*m = Money{}

		return nil
	}

	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("money: %w", err)
	}

	amount, currency, _ := strings.Cut(s, " ")

	parsed, err := FromDecimal(amount, currency)
	if err != nil {
		return err
	}

	*m = parsed

	return nil
}

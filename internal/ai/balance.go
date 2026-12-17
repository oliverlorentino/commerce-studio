package ai

import (
	"context"
	"net/http"
	"regexp"
)

type Credit struct {
	Currency string `json:"currency"`
	Total    string `json:"total_balance"`
}

type Balance struct {
	Available bool     `json:"is_available"`
	Credits   []Credit `json:"balance_infos"`
}

var amount = regexp.MustCompile(`^-?[0-9]{1,18}(\.[0-9]{1,12})?$`)

// Decode only the fields the owner needs. Never proxy arbitrary account or
// error payloads into the browser.
func (c Client) Balance(ctx context.Context) (Balance, error) {
	var b Balance
	if err := c.request(ctx, http.MethodGet, "user/balance", nil, &b); err != nil {
		return Balance{}, err
	}
	if len(b.Credits) == 0 {
		return Balance{}, ErrUnavailable
	}
	for _, v := range b.Credits {
		if (v.Currency != "CNY" && v.Currency != "USD") || !amount.MatchString(v.Total) {
			return Balance{}, ErrUnavailable
		}
	}
	return b, nil
}

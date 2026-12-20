
package handlers

import (
	"math/big"
	"strings"
)

func isValidPaymentAmount(value string) bool {
	value = strings.TrimSpace(value)

	amount, ok := new(big.Rat).SetString(value)
	if !ok || amount.Sign() <= 0 {
		return false
	}

	// Reject amounts with more than two decimal places.
	parts := strings.Split(value, ".")
	if len(parts) > 2 {
		return false
	}
	if len(parts) == 2 && len(parts[1]) > 2 {
		return false
	}

	return true
}
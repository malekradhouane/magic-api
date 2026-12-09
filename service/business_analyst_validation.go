package service

import (
	"errors"
	"math/big"
	"strings"

	"github.com/google/uuid"
	"github.com/malekradhouane/magic/internal/analyst"
)

var errInvalidReport = errors.New("inconsistent analyst report")

// Only publish comparisons if their displayed totals reproduce the SQL percentage.
func validateAnalystRows(tool string, rows []analyst.Row) error {
	if len(rows) == 0 {
		return nil
	}
	if len(rows) > 10 || (tool == analyst.Sales && len(rows) != 1) {
		return errInvalidReport
	}
	product := tool == analyst.Declines || tool == analyst.Top || tool == analyst.Dead || tool == analyst.Conversion
	seen := map[string]bool{}
	for i, row := range rows {
		if strings.TrimSpace(row.Label) == "" || !decimalValue.MatchString(row.Value) {
			return errInvalidReport
		}
		if strings.HasPrefix(row.Value, "-") && (tool != analyst.Compare || i != 2) {
			return errInvalidReport
		}
		if tool != analyst.Compare && row.Unit != "" {
			return errInvalidReport
		}
		if product {
			parsed, err := uuid.Parse(row.ProductID)
			if err != nil || parsed == uuid.Nil || seen[row.ProductID] {
				return errInvalidReport
			}
			seen[row.ProductID] = true
		} else if row.ProductID != "" {
			return errInvalidReport
		}
		count := tool == analyst.Top || tool == analyst.Dead || tool == analyst.Orders || (tool == analyst.Compare && i >= 3)
		if count && strings.Contains(row.Value, ".") {
			return errInvalidReport
		}
	}
	if tool != analyst.Compare {
		return nil
	}
	if len(rows) != 5 {
		return errInvalidReport
	}
	for i, unit := range []string{"TND", "TND", "%", "commandes", "commandes"} {
		if rows[i].Unit != unit {
			return errInvalidReport
		}
	}
	previous, _ := new(big.Rat).SetString(rows[0].Value)
	current, _ := new(big.Rat).SetString(rows[1].Value)
	if previous.Sign() <= 0 {
		return errInvalidReport
	}
	difference := new(big.Rat).Sub(current, previous)
	change := difference.Mul(difference, big.NewRat(100, 1))
	rounded, _ := new(big.Rat).SetString(change.Quo(change, previous).FloatString(2))
	reported, _ := new(big.Rat).SetString(rows[2].Value)
	if rounded.Cmp(reported) != 0 {
		return errInvalidReport
	}
	return nil
}

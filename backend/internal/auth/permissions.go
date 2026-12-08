package auth

import "slices"

const (
	PermOrdersCreate  = "orders:create"
	PermOrdersRead    = "orders:read"
	PermOrdersCancel  = "orders:cancel"
	PermOrdersReplace = "orders:replace"
	PermTradesRead    = "trades:read"
	PermPositionsRead = "positions:read"
	// PermMarketDataRead grants only the market-wide data that names no
	// participant (Params, market trades, order book, classes, instruments),
	// so a token for a public website reads nothing of its firm.
	PermMarketDataRead = "marketdata:read"
)

var AllPermissions = []string{
	PermOrdersCreate,
	PermOrdersRead,
	PermOrdersCancel,
	PermOrdersReplace,
	PermTradesRead,
	PermPositionsRead,
	PermMarketDataRead,
}

// MarketDataPermissions open the market-wide data: orders:read always has,
// marketdata:read is the same data without the firm's orders.
var MarketDataPermissions = []string{PermOrdersRead, PermMarketDataRead}

var ReadOnlyPermissions = []string{
	PermOrdersRead,
	PermTradesRead,
	PermPositionsRead,
}

func IsValidPermission(p string) bool {
	return slices.Contains(AllPermissions, p)
}

// NormalizePermissions validates a token permission list. An omitted list
// grants read-only access: trading permissions must be explicit.
func NormalizePermissions(in []string) ([]string, bool) {
	if len(in) == 0 {
		out := make([]string, len(ReadOnlyPermissions))
		copy(out, ReadOnlyPermissions)
		return out, true
	}
	seen := map[string]bool{}
	var out []string
	for _, p := range in {
		if !IsValidPermission(p) {
			return nil, false
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out, true
}

func HasPermission(perms []string, required string) bool {
	return slices.Contains(perms, required)
}

// HasAnyPermission reports whether perms holds at least one of required.
func HasAnyPermission(perms []string, required ...string) bool {
	for _, p := range required {
		if HasPermission(perms, p) {
			return true
		}
	}
	return false
}

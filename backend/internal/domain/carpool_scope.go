package domain

import "context"

const (
	CarpoolGeminiScopeID int64 = 2
	CarpoolDualScopeID   int64 = 3
)

type carpoolScopeKey struct{}

// WithCarpoolScope selects the catalog, membership and ledger for a request.
// Gateway admission derives the scope from the authenticated group instead.
func WithCarpoolScope(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, carpoolScopeKey{}, id)
}

func CarpoolScope(ctx context.Context) int64 {
	if id, ok := ctx.Value(carpoolScopeKey{}).(int64); ok {
		return id
	}
	return CarpoolGlobalScopeID
}

// Background reset jobs process all scopes. An HTTP request is always scoped.
func MatchesCarpoolScope(ctx context.Context, id int64) bool {
	requested, ok := ctx.Value(carpoolScopeKey{}).(int64)
	return !ok || requested == id
}

func ValidCarpoolScope(id int64) bool {
	return id == CarpoolGlobalScopeID || id == CarpoolGeminiScopeID
}

func ValidCarpoolPlanScope(id int64) bool {
	return id == CarpoolGlobalScopeID || id == CarpoolGeminiScopeID || id == CarpoolDualScopeID
}

func DefaultCarpoolConcurrency(scopeID int64, code string) int {
	switch scopeID {
	case CarpoolDualScopeID:
		// Each side gets this many independent slots. New tiers carry an explicit limit.
		if code == "two_seat" {
			return 3
		}
		return 2
	case CarpoolGlobalScopeID, CarpoolGeminiScopeID:
		if code == "four_seat" {
			return 2
		}
		return 3
	default:
		return 2
	}
}

func CarpoolPlatform(scopeID int64) string {
	switch scopeID {
	case CarpoolGlobalScopeID:
		return PlatformOpenAI
	case CarpoolGeminiScopeID:
		return PlatformGemini
	}
	return ""
}

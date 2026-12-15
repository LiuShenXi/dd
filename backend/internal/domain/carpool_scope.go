package domain

import "context"

const CarpoolGeminiScopeID int64 = 2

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

func CarpoolPlatform(scopeID int64) string {
	switch scopeID {
	case CarpoolGlobalScopeID:
		return PlatformOpenAI
	case CarpoolGeminiScopeID:
		return PlatformGemini
	}
	return ""
}

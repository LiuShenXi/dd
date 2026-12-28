package web

import "context"

// PublicProducts contains only the enabled, anonymous storefront projection.
type PublicProducts map[string]PublicProduct
type ProductReader func(context.Context) (PublicProducts, error)

type PublicProduct struct {
	Status, Rules string
	Tiers         []PublicTier
}

type PublicTier struct {
	Name, Price, Quota       string
	Days, Cycle, Concurrency int
}

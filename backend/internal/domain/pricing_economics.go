package domain

// PricingEconomics is the P0 sales/purchase/profit snapshot attached to one
// settled usage row. Fields are pointers where "unknown" is materially
// different from zero: a missing purchase cost must never look like free
// inventory.
type PricingEconomics struct {
	SalesCost        *float64
	PurchaseCost     *float64
	PurchaseCurrency *string
	PurchaseFxRate   *float64
	GrossProfit      *float64
	Snapshot         []byte
}

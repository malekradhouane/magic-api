// Package analyst defines the fixed contract between routing, reporting and storage.
package analyst

import "time"

type Input struct {
	Question string `json:"question"`
	Month    string `json:"month"`
}

// Row contains only catalog identities, aggregate labels and decimal values from the store.
type Row struct {
	Unit      string `json:"unit,omitempty"`
	ProductID string `json:"product_id,omitempty"`
	Label     string `json:"label"`
	Value     string `json:"value"`
}

type Report struct {
	EstimatedUSD string `json:"estimated_usd,omitempty"`
	Title        string `json:"title,omitempty"`
	Tool         string `json:"tool,omitempty"`
	Period       string `json:"period"`
	Source       string `json:"source,omitempty"`
	Unit         string `json:"unit,omitempty"`
	Rows         []Row  `json:"rows,omitempty"`
	Note         string `json:"note,omitempty"`
	Hypothesis   string `json:"hypothesis,omitempty"`
	ModelCalled  bool   `json:"model_called"`
	InputTokens  int    `json:"input_tokens"`
	OutputTokens int    `json:"output_tokens"`
	UsageKnown   bool   `json:"usage_known"`
}

type Window struct{ From, Until time.Time }

const (
	Declines    = "get_product_declines"
	Sales       = "get_sales_metrics"
	Top         = "get_top_products"
	Slow        = "slow_products"
	Dead        = "get_dead_stock"
	Conversion  = "get_conversion_metrics"
	Compare     = "compare_periods"
	Orders      = "get_order_metrics"
	Margin      = "margin"
	Actions     = "actions"
	Unsupported = "unsupported"
)

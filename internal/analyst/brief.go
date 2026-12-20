package analyst

type SalesDay struct {
	Day     string  `json:"day"`
	Revenue float64 `json:"revenue"`
	Orders  int64   `json:"orders"`
}

type SalesTotals struct {
	Revenue float64  `json:"revenue"`
	Orders  int64    `json:"orders"`
	Basket  *float64 `json:"basket"`
}

type ProductMovement struct {
	Stock         *int64  `json:"stock"`
	ProductID     string  `json:"product_id"`
	Name          string  `json:"name"`
	Current       float64 `json:"current"`
	Previous      float64 `json:"previous"`
	Change        float64 `json:"change"`
	Units         int64   `json:"units"`
	PreviousUnits int64   `json:"previous_units"`
}

type SalesBridge struct {
	Volume float64 `json:"volume"`
	Basket float64 `json:"basket"`
}

type SalesBrief struct {
	Bridge        *SalesBridge      `json:"bridge"`
	Start         string            `json:"start"`
	End           string            `json:"end"`
	PreviousStart string            `json:"previous_start"`
	PreviousEnd   string            `json:"previous_end"`
	Current       SalesTotals       `json:"current"`
	Previous      SalesTotals       `json:"previous"`
	Timeline      []SalesDay        `json:"timeline"`
	Gains         []ProductMovement `json:"gains"`
	Losses        []ProductMovement `json:"losses"`
}

package domain

// Option is a compact master dropdown item.
type Option struct {
	ID       int     `json:"id"`
	Code     string  `json:"code"`
	Name     string  `json:"name"`
	Subtitle *string `json:"subtitle,omitempty"`
}

// UnitOption is a unit dropdown item with its symbol.
type UnitOption struct {
	ID     int    `json:"id"`
	Code   string `json:"code"`
	Name   string `json:"name"`
	Symbol string `json:"symbol"`
}

// Options groups every master dropdown required by the purchasing workspace.
type Options struct {
	Vendors     []Option     `json:"vendors"`
	Companies   []Option     `json:"companies"`
	Departments []Option     `json:"departments"`
	Outlets     []Option     `json:"outlets"`
	Couriers    []Option     `json:"couriers"`
	Units       []UnitOption `json:"units"`
}

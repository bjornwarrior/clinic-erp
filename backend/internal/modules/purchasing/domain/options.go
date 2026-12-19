package domain

// Option is a compact master dropdown item.
type Option struct {
	ID        int     `json:"id"`
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	Subtitle  *string `json:"subtitle,omitempty"`
	CompanyID *int    `json:"company_id,omitempty"`
}

// UnitOption is a unit dropdown item with its symbol.
type UnitOption struct {
	ID     int    `json:"id"`
	Code   string `json:"code"`
	Name   string `json:"name"`
	Symbol string `json:"symbol"`
}

// Options groups every master dropdown required by the purchasing workspace.
// The default_* fields pre-fill the create forms from the signed-in user's
// primary employee placement and the active outlet.
type Options struct {
	Vendors             []Option     `json:"vendors"`
	Companies           []Option     `json:"companies"`
	Departments         []Option     `json:"departments"`
	Outlets             []Option     `json:"outlets"`
	Couriers            []Option     `json:"couriers"`
	Units               []UnitOption `json:"units"`
	PaymentMethods      []Option     `json:"payment_methods"`
	Banks               []Option     `json:"banks"`
	PaymentGateways     []Option     `json:"payment_gateways"`
	DefaultDepartmentID *int         `json:"default_department_id,omitempty"`
	DefaultCompanyID    *int         `json:"default_company_id,omitempty"`
	DefaultOutletID     *int         `json:"default_outlet_id,omitempty"`
}

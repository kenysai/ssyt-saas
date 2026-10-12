package invoice

import "time"

// Party is the customer an invoice is addressed to (Bill To / Ship To).
type Party struct {
	Name    string `json:"name"`
	Address string `json:"address"` // may include the tax code, one line per line
}

// SellerInfo is the copy of a seller's details printed on an invoice.
type SellerInfo struct {
	Name        string `json:"name"`
	Address     string `json:"address"`
	Phone       string `json:"phone"`
	Fax         string `json:"fax"`
	VATNumber   string `json:"vat_number"`
	BankName    string `json:"bank_name"`
	BankAddress string `json:"bank_address"`
	BankAccount string `json:"bank_account"`
	AccountName string `json:"account_name"`
	SwiftCode   string `json:"swift_code"`
}

// LineItemInput is one row as the user types it; the amount is always computed.
type LineItemInput struct {
	Quantity    float64 `json:"quantity"`
	Description string  `json:"description"`
	UnitPrice   float64 `json:"unit_price"`
}

// LineItem is one printed row.
type LineItem struct {
	Quantity    float64 `json:"quantity"`
	Description string  `json:"description"`
	UnitPrice   float64 `json:"unit_price"`
	Amount      float64 `json:"amount"`
}

// CreateInvoiceRequest is what the invoice form submits. The totals are not part of it:
// the server computes them.
type CreateInvoiceRequest struct {
	SellerID      int             `json:"seller_id"`
	InvoiceDate   string          `json:"invoice_date"`   // YYYY-MM-DD
	InvoiceSuffix string          `json:"invoice_suffix"` // empty = the seller's own suffix
	Currency      string          `json:"currency"`       // empty = USD
	BillTo        Party           `json:"bill_to"`
	ShipTo        *Party          `json:"ship_to"` // omitted = same as Bill To
	Comments      string          `json:"comments"`
	Salesperson   string          `json:"salesperson"`
	PONumber      string          `json:"po_number"`
	ShipDate      string          `json:"ship_date"` // YYYY-MM-DD or empty
	ShipVia       string          `json:"ship_via"`
	FOBPoint      string          `json:"fob_point"`
	Terms         string          `json:"terms"`
	Items         []LineItemInput `json:"items"`
	TaxRate       float64         `json:"tax_rate"` // percent, e.g. 6 or 6.25
	Shipping      float64         `json:"shipping"` // shipping & handling
	// SaveParty keeps the Bill To (name and address) in the saved customers when it is not there yet. A Bill To that
	// is already saved has its use counted either way.
	SaveParty bool `json:"save_party"`
}

// Content is everything that is printed on an invoice, saved as it was when it was issued.
type Content struct {
	Seller      SellerInfo `json:"seller"`
	BillTo      Party      `json:"bill_to"`
	ShipTo      Party      `json:"ship_to"`
	Comments    string     `json:"comments"`
	Salesperson string     `json:"salesperson"`
	PONumber    string     `json:"po_number"`
	ShipDate    string     `json:"ship_date"`
	ShipVia     string     `json:"ship_via"`
	FOBPoint    string     `json:"fob_point"`
	Terms       string     `json:"terms"`
	Items       []LineItem `json:"items"`
	TaxRate     float64    `json:"tax_rate"`
}

const (
	StatusIssued = "issued"
	StatusVoid   = "void"
)

// Invoice is an issued invoice. Content is only filled for a single invoice, not in lists.
type Invoice struct {
	ID            int        `json:"id"`
	InvoiceNo     string     `json:"invoice_no"`
	InvoiceDate   string     `json:"invoice_date"`
	SellerID      *int       `json:"seller_id"`
	Currency      string     `json:"currency"`
	BillToName    string     `json:"bill_to_name"`
	Subtotal      float64    `json:"subtotal"`
	TaxAmount     float64    `json:"tax_amount"`
	Shipping      float64    `json:"shipping"`
	Total         float64    `json:"total"`
	Status        string     `json:"status"`
	VoidReason    *string    `json:"void_reason"`
	VoidedAt      *time.Time `json:"voided_at"`
	CreatedBy     string     `json:"created_by"`
	CreatedByName string     `json:"created_by_name"`
	CreatedAt     time.Time  `json:"created_at"`
	Content       *Content   `json:"content,omitempty"`
}

// InvoiceFilter narrows the history list.
type InvoiceFilter struct {
	Status   string
	Keyword  string // invoice number or customer name
	Page     int
	PageSize int
}

type InvoiceListResponse struct {
	Items    []*Invoice `json:"items"`
	Total    int        `json:"total"`
	Page     int        `json:"page"`
	PageSize int        `json:"page_size"`
}

// VoidInvoiceRequest is the body for voiding an invoice.
type VoidInvoiceRequest struct {
	Reason string `json:"reason"`
}

// SavedParty is a customer entity (a name and an address) kept to be picked on later invoices. It is not tied to a
// client: one client can have several entities, each with its own name and address.
type SavedParty struct {
	ID         int        `json:"id"`
	Name       string     `json:"name"`
	Address    string     `json:"address"`
	Note       string     `json:"note"` // tells entries apart, e.g. "Vietnam entity"
	UseCount   int        `json:"use_count"`
	LastUsedAt *time.Time `json:"last_used_at"`
	CreatedBy  string     `json:"created_by"`
	CreatedAt  time.Time  `json:"created_at"`
}

// SavedPartyRequest is the body for adding or changing a saved customer.
type SavedPartyRequest struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Note    string `json:"note"`
}

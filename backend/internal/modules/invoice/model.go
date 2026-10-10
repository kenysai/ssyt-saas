package invoice

import "time"

// Seller is a company invoices can be issued from, with the payment details printed at the
// bottom of each invoice.
type Seller struct {
	ID            int       `json:"id"`
	Name          string    `json:"name"`
	Address       string    `json:"address"` // one line per address line
	Phone         string    `json:"phone"`
	Fax           string    `json:"fax"`
	VATNumber     string    `json:"vat_number"`
	BankName      string    `json:"bank_name"`
	BankAddress   string    `json:"bank_address"`
	BankAccount   string    `json:"bank_account"`
	AccountName   string    `json:"account_name"`
	SwiftCode     string    `json:"swift_code"`
	InvoiceSuffix string    `json:"invoice_suffix"` // letters after the day's sequence in the invoice number
	IsDefault     bool      `json:"is_default"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// SellerRequest is the body for creating and updating a seller.
type SellerRequest struct {
	Name          string `json:"name"`
	Address       string `json:"address"`
	Phone         string `json:"phone"`
	Fax           string `json:"fax"`
	VATNumber     string `json:"vat_number"`
	BankName      string `json:"bank_name"`
	BankAddress   string `json:"bank_address"`
	BankAccount   string `json:"bank_account"`
	AccountName   string `json:"account_name"`
	SwiftCode     string `json:"swift_code"`
	InvoiceSuffix string `json:"invoice_suffix"`
	IsDefault     bool   `json:"is_default"`
}

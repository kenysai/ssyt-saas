package invoice

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	ErrSellerNotFound      = errors.New("invoice seller not found")
	ErrSellerNameRequired  = errors.New("seller name is required")
	ErrInvalidSuffix       = errors.New("invoice suffix must be 1-10 letters or digits")
	ErrFieldTooLong        = errors.New("field is too long")
	ErrDeleteDefaultSeller = errors.New("the default seller cannot be deleted; make another seller the default first")
	ErrUnsetDefaultSeller  = errors.New("the default seller cannot be unset; make another seller the default instead")
)

const defaultSuffix = "SH"

var suffixPattern = regexp.MustCompile(`^[A-Za-z0-9]{1,10}$`)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) ListSellers(ctx context.Context) ([]*Seller, error) {
	return s.repo.ListSellers(ctx)
}

// normalizeSeller trims and validates a request into a seller (ID and flags aside).
func normalizeSeller(req *SellerRequest) (*Seller, error) {
	seller := &Seller{
		Name:          strings.TrimSpace(req.Name),
		Address:       strings.TrimSpace(req.Address),
		Phone:         strings.TrimSpace(req.Phone),
		Fax:           strings.TrimSpace(req.Fax),
		VATNumber:     strings.TrimSpace(req.VATNumber),
		BankName:      strings.TrimSpace(req.BankName),
		BankAddress:   strings.TrimSpace(req.BankAddress),
		BankAccount:   strings.TrimSpace(req.BankAccount),
		AccountName:   strings.TrimSpace(req.AccountName),
		SwiftCode:     strings.TrimSpace(req.SwiftCode),
		InvoiceSuffix: strings.ToUpper(strings.TrimSpace(req.InvoiceSuffix)),
		IsDefault:     req.IsDefault,
	}
	if seller.Name == "" {
		return nil, ErrSellerNameRequired
	}
	if seller.InvoiceSuffix == "" {
		seller.InvoiceSuffix = defaultSuffix
	}
	if !suffixPattern.MatchString(seller.InvoiceSuffix) {
		return nil, ErrInvalidSuffix
	}
	for field, lim := range map[string]struct {
		v   string
		max int
	}{
		"name": {seller.Name, 255}, "address": {seller.Address, 1000}, "phone": {seller.Phone, 100},
		"fax": {seller.Fax, 100}, "vat_number": {seller.VATNumber, 100}, "bank_name": {seller.BankName, 255},
		"bank_address": {seller.BankAddress, 1000}, "bank_account": {seller.BankAccount, 100},
		"account_name": {seller.AccountName, 255}, "swift_code": {seller.SwiftCode, 50},
	} {
		if utf8.RuneCountInString(lim.v) > lim.max {
			return nil, fmt.Errorf("%w: %s (max %d)", ErrFieldTooLong, field, lim.max)
		}
	}
	return seller, nil
}

func (s *Service) CreateSeller(ctx context.Context, req *SellerRequest) (*Seller, error) {
	seller, err := normalizeSeller(req)
	if err != nil {
		return nil, err
	}
	if err := s.repo.CreateSeller(ctx, seller); err != nil {
		return nil, err
	}
	return seller, nil
}

func (s *Service) UpdateSeller(ctx context.Context, id int, req *SellerRequest) (*Seller, error) {
	current, err := s.repo.GetSeller(ctx, id)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, ErrSellerNotFound
	}
	seller, err := normalizeSeller(req)
	if err != nil {
		return nil, err
	}
	if current.IsDefault && !seller.IsDefault {
		return nil, ErrUnsetDefaultSeller
	}
	seller.ID = id
	if err := s.repo.UpdateSeller(ctx, seller); err != nil {
		return nil, err
	}
	return s.repo.GetSeller(ctx, id)
}

func (s *Service) DeleteSeller(ctx context.Context, id int) error {
	current, err := s.repo.GetSeller(ctx, id)
	if err != nil {
		return err
	}
	if current == nil {
		return ErrSellerNotFound
	}
	if current.IsDefault {
		return ErrDeleteDefaultSeller
	}
	return s.repo.DeleteSeller(ctx, id)
}

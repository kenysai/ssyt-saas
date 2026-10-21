package company

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestFormatEmployeeNo(t *testing.T) {
	cases := []struct {
		prefix   string
		width, n int
		want     string
	}{
		{"SS", 5, 10555, "SS10555"},
		{"SS", 5, 7, "SS00007"},
		{"", 3, 1, "001"},
		{"X", 2, 12345, "X12345"},
	}
	for _, c := range cases {
		if got := FormatEmployeeNo(c.prefix, c.width, c.n); got != c.want {
			t.Errorf("got %s want %s", got, c.want)
		}
	}
}

func TestNextFreeEmployeeNo(t *testing.T) {
	taken := map[string]bool{"SS00001": true, "SS00002": true, "SS00004": true}
	no, next, err := NextFreeEmployeeNo("SS", 5, 1, func(s string) (bool, error) { return taken[s], nil })
	if err != nil || no != "SS00003" || next != 4 {
		t.Fatalf("got %s %d %v", no, next, err)
	}
	no, next, _ = NextFreeEmployeeNo("SS", 5, 4, func(s string) (bool, error) { return taken[s], nil })
	if no != "SS00005" || next != 6 {
		t.Fatalf("got %s %d", no, next)
	}
	boom := errors.New("boom")
	if _, _, err := NextFreeEmployeeNo("SS", 5, 1, func(string) (bool, error) { return false, boom }); err != boom {
		t.Fatal("error not propagated")
	}
	// every number taken: a 409 with its own code, not an internal error
	if _, _, err := NextFreeEmployeeNo("SS", 1, 0, func(string) (bool, error) { return true, nil }); !errors.Is(err, ErrEmployeeNoExhausted) {
		t.Fatalf("all taken: got %v", err)
	}
}

func TestValidateRequest(t *testing.T) {
	ok := SaveCompanyRequest{Name: " A ", EmployeeNoPrefix: "JJ", EmployeeNoWidth: 5}
	if err := ValidateRequest(&ok); err != nil || ok.Name != "A" {
		t.Fatalf("valid rejected: %v", err)
	}
	bad := []struct {
		req SaveCompanyRequest
		err error
	}{
		{SaveCompanyRequest{Name: " ", EmployeeNoWidth: 5}, ErrNameRequired},
		{SaveCompanyRequest{Name: "a", EmployeeNoPrefix: "S-S", EmployeeNoWidth: 5}, ErrInvalidPrefix},
		{SaveCompanyRequest{Name: "a", EmployeeNoPrefix: "123456789012345678901", EmployeeNoWidth: 5}, ErrInvalidPrefix},
		{SaveCompanyRequest{Name: "a", EmployeeNoWidth: 0}, ErrInvalidWidth},
		{SaveCompanyRequest{Name: "a", EmployeeNoWidth: 13}, ErrInvalidWidth},
		{SaveCompanyRequest{Name: "a", EmployeeNoWidth: 5, EmployeeNoNext: -1}, ErrInvalidNext},
	}
	for i, b := range bad {
		if err := ValidateRequest(&b.req); err != b.err {
			t.Errorf("case %d: got %v want %v", i, err, b.err)
		}
	}
}

func TestValidateOfferFields(t *testing.T) {
	str := func(s string) *string { return &s }
	days := func(n int) OptInt { return OptInt{Set: true, Value: &n} }
	long := func(n int) string { return strings.Repeat("字", n) }
	base := func() SaveCompanyRequest { return SaveCompanyRequest{Name: "Legal", EmployeeNoWidth: 5} }

	// cleaned: the display name's whitespace is collapsed, an empty one becomes the legal name, the rest is trimmed
	req := base()
	req.DisplayName, req.HRPhone, req.OfferPayrollBank = str("  A   B "), str(" 021 "), str(" Bank ")
	if err := ValidateRequest(&req); err != nil || *req.DisplayName != "A B" || *req.HRPhone != "021" || *req.OfferPayrollBank != "Bank" {
		t.Fatalf("cleaning: %v %v", err, req)
	}
	req = base()
	req.DisplayName = str("   ")
	if err := ValidateRequest(&req); err != nil || *req.DisplayName != "Legal" {
		t.Fatalf("empty display name: %v", err)
	}
	// not sent stays not sent
	req = base()
	if err := ValidateRequest(&req); err != nil || req.DisplayName != nil || req.OfferValidDays.Set {
		t.Fatalf("absent fields: %v", err)
	}

	bad := []struct {
		name string
		mut  func(r *SaveCompanyRequest)
		err  error
	}{
		{"display name", func(r *SaveCompanyRequest) { r.DisplayName = str(long(129)) }, ErrDisplayNameTooLong},
		{"hr phone", func(r *SaveCompanyRequest) { r.HRPhone = str(long(33)) }, ErrHRPhoneTooLong},
		{"payroll bank", func(r *SaveCompanyRequest) { r.OfferPayrollBank = str(long(65)) }, ErrPayrollBankTooLong},
		{"internship", func(r *SaveCompanyRequest) { r.OfferInternshipClause = str(long(501)) }, ErrInternshipTooLong},
		{"documents", func(r *SaveCompanyRequest) { r.OfferDocuments = str(long(2001)) }, ErrDocumentsTooLong},
		{"days 0", func(r *SaveCompanyRequest) { r.OfferValidDays = days(0) }, ErrValidDaysInvalid},
		{"days 91", func(r *SaveCompanyRequest) { r.OfferValidDays = days(91) }, ErrValidDaysInvalid},
	}
	for _, b := range bad {
		r := base()
		b.mut(&r)
		if err := ValidateRequest(&r); err != b.err {
			t.Errorf("%s: got %v want %v", b.name, err, b.err)
		}
	}
	for _, n := range []int{1, 90} {
		r := base()
		r.OfferValidDays = days(n)
		if err := ValidateRequest(&r); err != nil {
			t.Errorf("days %d: %v", n, err)
		}
	}
}

func TestOptIntDistinguishesAbsentFromNull(t *testing.T) {
	var r SaveCompanyRequest
	if err := json.Unmarshal([]byte(`{"name":"x"}`), &r); err != nil || r.OfferValidDays.Set {
		t.Fatalf("absent: %v %+v", err, r.OfferValidDays)
	}
	r = SaveCompanyRequest{}
	if err := json.Unmarshal([]byte(`{"offer_valid_days":null}`), &r); err != nil || !r.OfferValidDays.Set || r.OfferValidDays.Value != nil {
		t.Fatalf("null: %v %+v", err, r.OfferValidDays)
	}
	r = SaveCompanyRequest{}
	if err := json.Unmarshal([]byte(`{"offer_valid_days":7}`), &r); err != nil || !r.OfferValidDays.Set || *r.OfferValidDays.Value != 7 {
		t.Fatalf("number: %v %+v", err, r.OfferValidDays)
	}
	if err := json.Unmarshal([]byte(`{"offer_valid_days":"7"}`), &r); err == nil {
		t.Fatal("a string must be refused")
	}
}

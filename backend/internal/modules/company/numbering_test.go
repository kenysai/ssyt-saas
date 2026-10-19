package company

import (
	"errors"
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

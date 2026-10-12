package invoice

import (
	"bytes"
	"compress/zlib"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ledongthuc/pdf"
)

// sampleInvoice is the invoice from the Excel template, with the customer's Vietnamese name.
func sampleInvoice() *Invoice {
	issued := time.Date(2026, 8, 7, 9, 30, 0, 0, time.UTC)
	return &Invoice{
		ID: 1, InvoiceNo: "2026080701SH", InvoiceDate: "2026-08-07", Currency: "USD", Status: StatusIssued,
		Subtotal: 143980.77, TaxAmount: 0, Shipping: 0, Total: 143980.77, CreatedAt: issued,
		Content: &Content{
			Seller: SellerInfo{
				Name: "DGT INFORMATION SYSTEMS GROUP COMPANY LIMITED", Address: "2F No.111 FuQuan Road\nShanghai ,China 200335",
				Phone: "+86-21-0000-0000", Fax: "+86-21-0000-0001", VATNumber: "VAT-TEST-1",
				BankName: "TEST BANK SHANGHAI BRANCH", BankAddress: "No. 1, Test Road, Shanghai, China",
				BankAccount: "000111222333", AccountName: "DGT INFORMATION SYSTEMS GROUP COMPANY LIMITED", SwiftCode: "TESTCNBSXXX",
			},
			BillTo: Party{
				Name:    "CÔNG TY TNHH FLOATING CUBE STUDIOS (VIỆT NAM)",
				Address: "Tầng 4, Số 9 Đinh Tiên Hoàng, Phường Sài Gòn, Thành phố Hồ Chí Minh, Việt Nam\nTax code: 0000000000",
			},
			ShipTo: Party{
				Name:    "CÔNG TY TNHH FLOATING CUBE STUDIOS (VIỆT NAM)",
				Address: "Tầng 4, Số 9 Đinh Tiên Hoàng, Phường Sài Gòn, Thành phố Hồ Chí Minh, Việt Nam",
			},
			Salesperson: "Stephen", ShipDate: "2026-08-07",
			Items: []LineItem{{
				Quantity: 1, UnitPrice: 143980.77, Amount: 143980.77,
				Description: "Fees for Technical Services\nEpos VN Project  - July 2026",
			}},
		},
	}
}

func extractText(t *testing.T, data []byte) string {
	t.Helper()
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("the output is not a readable PDF: %v", err)
	}
	reader, err := r.GetPlainText()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(reader)
	return string(b)
}

// usedRunes lists the characters the PDF's embedded fonts have a glyph for, read from the
// CIDToGIDMap that fpdf writes (a table with two bytes per code point, non-zero where a glyph is
// embedded). The plain-text reader cannot decode non-ASCII text from an embedded font, so this
// is how the tests see that Vietnamese letters are really in the file, and as single letters.
func usedRunes(t *testing.T, data []byte) map[rune]bool {
	t.Helper()
	out := map[rune]bool{}
	for _, m := range regexp.MustCompile(`(?s)stream\r?\n(.*?)endstream`).FindAllSubmatch(data, -1) {
		zr, err := zlib.NewReader(bytes.NewReader(m[1]))
		if err != nil {
			continue
		}
		if raw, err := io.ReadAll(zr); err == nil && len(raw) == 2*0x10000 {
			for r := 0; r < 0x10000; r++ {
				if raw[2*r] != 0 || raw[2*r+1] != 0 {
					out[rune(r)] = true
				}
			}
		}
	}
	if len(out) == 0 {
		t.Fatal("found no CIDToGIDMap in the PDF")
	}
	return out
}

func TestRenderPDFHoldsTheInvoiceAndVietnameseText(t *testing.T) {
	data, err := renderPDF(sampleInvoice())
	if err != nil {
		t.Fatal(err)
	}
	// INVOICE_SAMPLE_OUT=/some/file.pdf go test -run TestRenderPDF ./internal/modules/invoice/ writes the
	// sample out for looking at.
	if out := os.Getenv("INVOICE_SAMPLE_OUT"); out != "" {
		if err := os.WriteFile(out, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatal("not a PDF")
	}
	text := extractText(t, data)
	for _, want := range []string{
		"INVOICE", "2026080701SH", "2026/8/7", "Stephen",
		"Tax code: 0000000000",
		"US$143,980.77", "SUBTOTAL", "TOTAL", "TAX RATE", "0%",
		"Fees for Technical Services", "Epos VN Project",
		"TESTCNBSXXX", "000111222333", "THANK YOU FOR YOUR BUSINESS!",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the PDF text is missing %q", want)
		}
	}
	if strings.Contains(text, "VOID") {
		t.Error("an issued invoice must not carry the VOID mark")
	}
	// Vietnamese letters (Ô Ệ Đ ầ ố ờ ...) are in the embedded font and mapped; this is why a
	// font is embedded instead of the built-in PDF fonts.
	got := usedRunes(t, data)
	for _, r := range "ÔỆĐầốờưệ" {
		if !got[r] {
			t.Errorf("the PDF has no glyph embedded for %q", r)
		}
	}
}

func TestRenderPDFPrintsTheSameEveryTime(t *testing.T) {
	// The file's bytes can differ between runs (the font subset is assembled from a map), but what it
	// shows must not: same text on the same number of pages.
	a := mustRender(t, sampleInvoice())
	b := mustRender(t, sampleInvoice())
	if extractText(t, a) != extractText(t, b) {
		t.Fatal("printing the same invoice twice must show the same content")
	}
}

func TestRenderPDFComposesCombiningMarks(t *testing.T) {
	inv := sampleInvoice()
	// "Việt" typed with combining marks (e + dot below + circumflex, as some keyboards produce).
	// Printed as is, the marks would sit beside the letter; they must be composed into one glyph.
	inv.Content.BillTo.Name = "Vie\u0323\u0302t Nam"
	got := usedRunes(t, mustRender(t, inv))
	if !got['ệ'] {
		t.Error("the composed letter ệ is missing")
	}
	if got['\u0323'] || got['\u0302'] {
		t.Error("loose combining marks reached the PDF; the text was not composed")
	}
}

func TestRenderPDFVoidMark(t *testing.T) {
	inv := sampleInvoice()
	inv.Status = StatusVoid
	if !strings.Contains(extractText(t, mustRender(t, inv)), "VOID") {
		t.Error("a void invoice must be marked VOID")
	}
}

func TestRenderPDFOptionalPartsAndManyLines(t *testing.T) {
	inv := sampleInvoice()
	inv.Content.Seller.Fax, inv.Content.Seller.BankAddress, inv.Content.Seller.VATNumber = "", "", ""
	inv.Content.Items = nil
	for i := 0; i < 9; i++ {
		inv.Content.Items = append(inv.Content.Items, LineItem{
			Quantity: 1.5, UnitPrice: 10, Amount: 15,
			Description: strings.Repeat("A long description that wraps over several lines. ", 6),
		})
	}
	inv.Content.Comments = strings.Repeat("Please pay on time. ", 20)
	data := mustRender(t, inv)
	text := extractText(t, data)
	if strings.Contains(text, "VAT Registration Number") || strings.Contains(text, "Bank address") {
		t.Error("empty payment details must be left out")
	}
	// nine tall rows do not fit one page; they continue on the next instead of being cut
	if strings.Count(text, "A long description") < 9 {
		t.Error("every line item must be printed, over as many pages as it takes")
	}
}

func mustRender(t *testing.T, inv *Invoice) []byte {
	t.Helper()
	data, err := renderPDF(inv)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// threeLines is what an invoice's description often looks like: what it is for, the project, the amount.
const threeLines = "Fees for Technical Services\nEpos VN Project - July 2026\nAmount: US$143,980.77"

func pageCount(t *testing.T, data []byte) int {
	t.Helper()
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	return r.NumPage()
}

// The table is filled out with empty rows to nine, as in the template, but never at the cost of the payment
// details: filling it out used to push them onto a second page and leave the bottom of the first one empty.
func TestRenderPDFTypicalInvoicesStayOnOnePage(t *testing.T) {
	for _, n := range []int{1, 2, 3} {
		inv := sampleInvoice()
		inv.Content.Items = nil
		for i := 0; i < n; i++ {
			inv.Content.Items = append(inv.Content.Items, LineItem{Quantity: 1, UnitPrice: 100, Amount: 100, Description: threeLines})
		}
		inv.Content.Comments = "Please pay within 30 days.\nThank you."
		if got := pageCount(t, mustRender(t, inv)); got != 1 {
			t.Errorf("%d items of three lines plus comments took %d pages, want 1", n, got)
		}
	}
}

func TestRenderPDFTotalsAndPaymentStayTogetherWhenTheTableIsLong(t *testing.T) {
	inv := sampleInvoice()
	inv.Content.Items = nil
	for i := 0; i < 9; i++ {
		inv.Content.Items = append(inv.Content.Items, LineItem{Quantity: 1, UnitPrice: 10, Amount: 10, Description: threeLines})
	}
	data := mustRender(t, inv)
	if pageCount(t, data) < 2 {
		t.Fatal("nine tall rows cannot fit one page")
	}
	text := extractText(t, data)
	for _, want := range []string{"SUBTOTAL", "TOTAL", "Payment Details", "THANK YOU FOR YOUR BUSINESS!"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q after a page break", want)
		}
	}
}

// pageContent is every page's drawing instructions, decompressed.
func pageContent(t *testing.T, data []byte) string {
	t.Helper()
	var out strings.Builder
	for _, m := range regexp.MustCompile(`(?s)stream\r?\n(.*?)endstream`).FindAllSubmatch(data, -1) {
		zr, err := zlib.NewReader(bytes.NewReader(m[1]))
		if err != nil {
			continue
		}
		if raw, err := io.ReadAll(zr); err == nil {
			out.Write(raw)
		}
	}
	return out.String()
}

// In the template the word INVOICE is Arial Black, 28 pt, in the pale blue-grey of the table headings.
func TestRenderPDFTitleLooksLikeTheTemplate(t *testing.T) {
	data := mustRender(t, sampleInvoice())
	if !bytes.Contains(data, []byte("utf8notosansblack")) {
		t.Error("the title must use the black-weight font")
	}
	content := pageContent(t, data)
	// Text is drawn as "q <its colour> rg BT ... ET Q". The table headings are filled with the same pale colour,
	// but their text is black, so text in #D8E4E8 is the title alone.
	if !strings.Contains(content, "q 0.847 0.894 0.910 rg") { // #D8E4E8
		t.Error("the title must be drawn in #D8E4E8")
	}
	if !strings.Contains(content, " 28.00 Tf") { // nothing else on the invoice is that big
		t.Error("the title must be 28 pt")
	}
}

package invoice

import (
	"bytes"
	_ "embed"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"golang.org/x/text/unicode/norm"
)

// Noto Sans (SIL Open Font License, see fonts/OFL.txt) covers Latin including Vietnamese, which
// the built-in PDF fonts do not: customers' names and addresses must print correctly.
//
//go:embed fonts/NotoSans-Regular.ttf
var fontRegular []byte

//go:embed fonts/NotoSans-Bold.ttf
var fontBold []byte

// Page geometry in mm (A4 portrait). The column widths follow the Excel template's
// A-F columns, scaled to the printable width.
const (
	pageW   = 210.0
	pageH   = 297.0
	margin  = 12.0
	contW   = pageW - 2*margin
	rowH    = 7.0
	lineH   = 4.4
	fontSz  = 9.0
	family  = "NotoSans"
	minRows = 9 // the template always shows nine item rows
)

var (
	colA = 28.5
	colB = 26.1
	colC = 29.0
	colD = 26.1
	colE = 25.5
	colF = contW - colA - colB - colC - colD - colE
)

type renderer struct {
	pdf *fpdf.Fpdf
	cur string // currency
}

// s puts text in the composed form (NFC): Vietnamese typed with combining marks would
// otherwise print the marks beside the letters instead of on them.
func s(v string) string { return norm.NFC.String(v) }

func (r *renderer) font(style string, size float64) { r.pdf.SetFont(family, style, size) }

// fit lowers the font size until txt fits in w, so a long value never runs out of its cell.
func (r *renderer) fit(style string, size, w float64, txt string) {
	r.font(style, size)
	for size > 6 && r.pdf.GetStringWidth(txt) > w-2 {
		size -= 0.5
		r.font(style, size)
	}
}

func (r *renderer) cell(x, y, w, h float64, txt, style string, size float64, align string, fill bool) {
	r.fit(style, size, w, txt)
	r.pdf.SetXY(x, y)
	border := "1"
	r.pdf.CellFormat(w, h, txt, border, 0, align, fill, 0, "")
}

func cents(v float64) int64 { return int64(math.Round(v * 100)) }

func fmtDate(v string) string {
	if d, err := time.Parse("2006-01-02", v); err == nil {
		return d.Format("2006/1/2")
	}
	return v
}

func (r *renderer) money(v float64) string { return formatMoney(r.cur, cents(v)) }

// lines splits text to the width of a cell, keeping explicit line breaks.
func (r *renderer) lines(txt string, w float64) []string {
	if txt == "" {
		return nil
	}
	return r.pdf.SplitText(txt, w)
}

func renderPDF(inv *Invoice) ([]byte, error) {
	c := inv.Content
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(margin, margin, margin)
	pdf.SetAutoPageBreak(true, margin)
	pdf.AddUTF8FontFromBytes(family, "", fontRegular)
	pdf.AddUTF8FontFromBytes(family, "B", fontBold)
	pdf.SetTitle(inv.InvoiceNo, true)
	pdf.SetCreator("DGT-SaaS", true)
	// The dates in the file are when the invoice was issued, not when it is printed.
	pdf.SetCreationDate(inv.CreatedAt)
	pdf.SetModificationDate(inv.CreatedAt)
	pdf.SetLineWidth(0.2)
	pdf.SetDrawColor(0, 0, 0)
	pdf.AddPage()
	r := &renderer{pdf: pdf, cur: inv.Currency}

	y := margin

	// --- Header: seller on the left, the word INVOICE on the right
	name := s(c.Seller.Name)
	r.fit("B", 14, contW-58, name)
	pdf.SetXY(margin, y)
	pdf.CellFormat(contW-55, 8, name, "", 0, "L", false, 0, "")
	r.font("", 24)
	pdf.SetXY(margin+contW-55, y-1)
	pdf.CellFormat(55, 10, "INVOICE", "", 0, "R", false, 0, "")
	y += 9
	r.font("", fontSz)
	for _, ln := range strings.Split(s(c.Seller.Address), "\n") {
		if ln = strings.TrimSpace(ln); ln != "" {
			pdf.SetXY(margin, y)
			pdf.CellFormat(contW, 4.2, ln, "", 0, "L", false, 0, "")
			y += 4.2
		}
	}
	var contact []string
	if c.Seller.Phone != "" {
		contact = append(contact, "Phone "+s(c.Seller.Phone))
	}
	if c.Seller.Fax != "" {
		contact = append(contact, "Fax "+s(c.Seller.Fax))
	}
	if len(contact) > 0 {
		pdf.SetXY(margin, y)
		pdf.CellFormat(contW, 4.2, strings.Join(contact, " "), "", 0, "L", false, 0, "")
		y += 4.2
	}
	y += 5

	// --- Date and number
	for _, row := range [][2]string{{"DATE:", fmtDate(inv.InvoiceDate)}, {"INVOICE #", inv.InvoiceNo}} {
		r.font("B", fontSz)
		pdf.SetXY(margin, y)
		pdf.CellFormat(28, 5.5, row[0], "", 0, "L", false, 0, "")
		r.font("", fontSz+1)
		pdf.CellFormat(70, 5.5, row[1], "", 0, "L", false, 0, "")
		y += 5.5
	}
	y += 3

	// --- Bill To / Ship To side by side
	half := (contW - 6) / 2
	h1 := r.party(margin, y, half, "Bill To:", c.BillTo)
	h2 := r.party(margin+half+6, y, half, "Ship To:", c.ShipTo)
	y += math.Max(h1, h2) + 3

	// --- Comments
	r.font("B", fontSz)
	pdf.SetXY(margin, y)
	pdf.CellFormat(contW, 5, "Comments or Special Instructions:", "", 0, "L", false, 0, "")
	y += 5
	r.font("", fontSz)
	if c.Comments != "" {
		pdf.SetXY(margin, y)
		pdf.MultiCell(contW, lineH, s(c.Comments), "", "L", false)
		y = pdf.GetY()
	}
	y += 3

	// --- Order information
	pdf.SetFillColor(216, 228, 232)
	widths := []float64{colA, colB, colC, colD, colE, colF}
	heads := []string{"SALESPERSON", "P.O. NUMBER", "SHIP DATE", "SHIP VIA", "F.O.B. POINT", "TERMS"}
	vals := []string{s(c.Salesperson), s(c.PONumber), fmtDate(c.ShipDate), s(c.ShipVia), s(c.FOBPoint), s(c.Terms)}
	x := margin
	for i, w := range widths {
		r.cell(x, y, w, 6.5, heads[i], "B", 8, "C", true)
		r.cell(x, y+6.5, w, rowH, vals[i], "", fontSz, "C", false)
		x += w
	}
	y += 6.5 + rowH + 4

	// --- Items
	y = r.itemsHeader(y)
	for i := 0; i < len(c.Items) || i < minRows; i++ {
		if i < len(c.Items) {
			it := c.Items[i]
			r.font("", fontSz)
			desc := s(it.Description)
			n := len(r.lines(desc, colB+colC+colD-3))
			h := math.Max(rowH, float64(n)*lineH+3)
			if y+h > pageH-margin {
				pdf.AddPage()
				y = r.itemsHeader(margin)
			}
			r.itemRow(y, h, formatPlain(it.Quantity), desc, r.money(it.UnitPrice), r.money(it.Amount))
			y += h
		} else {
			if y+rowH > pageH-margin {
				break
			}
			r.itemRow(y, rowH, "", "", "", "")
			y += rowH
		}
	}
	y += 2

	// --- Totals
	if y+5*6.5 > pageH-margin {
		pdf.AddPage()
		y = margin
	}
	labelX := margin + colA + colB + colC
	valueX := labelX + colD + colE
	pdf.SetFillColor(234, 234, 234)
	for _, t := range []struct {
		label, value string
		bold, fill   bool
	}{
		{"SUBTOTAL", r.money(inv.Subtotal), false, false},
		{"TAX RATE", formatPlain(c.TaxRate) + "%", false, false},
		{"SALES TAX", r.money(inv.TaxAmount), false, true},
		{"SHIPPING & HANDLING", r.money(inv.Shipping), false, false},
		{"TOTAL", r.money(inv.Total), true, true},
	} {
		style := ""
		if t.bold {
			style = "B"
		}
		r.font(style, fontSz-0.5)
		pdf.SetXY(labelX, y)
		pdf.CellFormat(colD+colE-2, 6.5, t.label, "", 0, "R", false, 0, "")
		r.cell(valueX, y, colF, 6.5, t.value, style, fontSz, "R", t.fill)
		y += 6.5
	}
	y += 6

	// --- Payment details
	if y+50 > pageH-margin-14 {
		pdf.AddPage()
		y = margin
	}
	r.font("B", fontSz+1)
	pdf.SetXY(margin, y)
	pdf.CellFormat(contW, 5, "Payment Details", "", 0, "L", false, 0, "")
	y += 5
	r.font("", fontSz)
	pdf.SetXY(margin, y)
	pdf.CellFormat(contW, 5, "Please wire transfer total amount to our account below:", "", 0, "L", false, 0, "")
	y += 7
	for _, row := range [][2]string{
		{"VAT Registration Number:", c.Seller.VATNumber}, {"Bank:", c.Seller.BankName},
		{"Bank address:", c.Seller.BankAddress}, {"Account:", c.Seller.BankAccount},
		{"Name:", c.Seller.AccountName}, {"Swift code:", c.Seller.SwiftCode},
	} {
		if strings.TrimSpace(row[1]) == "" {
			continue
		}
		r.font("B", fontSz)
		pdf.SetXY(margin, y)
		pdf.CellFormat(46, lineH+0.6, row[0], "", 0, "L", false, 0, "")
		pdf.SetXY(margin+46, y)
		pdf.MultiCell(contW-46, lineH+0.6, s(row[1]), "", "L", false)
		y = pdf.GetY()
	}
	y += 5
	r.font("", fontSz)
	pdf.SetXY(margin, y)
	pdf.CellFormat(contW, 5, "If you have any questions concerning this invoice, please contact us.", "", 0, "L", false, 0, "")
	y += 5

	// --- Footer thanks, at the bottom of the page
	r.font("B", fontSz+1)
	pdf.SetXY(margin, math.Max(y+6, pageH-margin-10))
	pdf.CellFormat(contW, 5, "THANK YOU FOR YOUR BUSINESS!", "", 0, "C", false, 0, "")

	if inv.Status == StatusVoid {
		for p := 1; p <= pdf.PageCount(); p++ {
			pdf.SetPage(p)
			r.watermark("VOID")
		}
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("render invoice pdf: %w", err)
	}
	return buf.Bytes(), nil
}

// party prints "Bill To:" or "Ship To:" with the name in bold and the address under it, and
// returns the height used.
func (r *renderer) party(x, y, w float64, label string, p Party) float64 {
	const labelW = 17.0
	r.font("B", fontSz)
	r.pdf.SetXY(x, y)
	r.pdf.CellFormat(labelW, lineH, label, "", 0, "L", false, 0, "")
	r.pdf.SetXY(x+labelW, y)
	r.pdf.MultiCell(w-labelW, lineH, s(p.Name), "", "L", false)
	if p.Address != "" {
		r.font("", fontSz)
		r.pdf.SetXY(x+labelW, r.pdf.GetY())
		r.pdf.MultiCell(w-labelW, lineH, s(p.Address), "", "L", false)
	}
	return r.pdf.GetY() - y
}

func (r *renderer) itemsHeader(y float64) float64 {
	r.pdf.SetFillColor(216, 228, 232)
	x := margin
	for _, col := range []struct {
		label string
		w     float64
	}{{"QUANTITY", colA}, {"DESCRIPTION", colB + colC + colD}, {"UNIT PRICE", colE}, {"AMOUNT", colF}} {
		r.cell(x, y, col.w, 6.5, col.label, "B", 8, "C", true)
		x += col.w
	}
	return y + 6.5
}

func (r *renderer) itemRow(y, h float64, qty, desc, unit, amount string) {
	x := margin
	widths := []float64{colA, colB + colC + colD, colE, colF}
	for _, w := range widths {
		r.pdf.Rect(x, y, w, h, "D")
		x += w
	}
	r.font("", fontSz)
	mid := y + (h-lineH)/2
	r.pdf.SetXY(margin, mid)
	r.pdf.CellFormat(colA, lineH, qty, "", 0, "C", false, 0, "")
	if desc != "" {
		r.pdf.SetXY(margin+colA+1.5, y+1.5)
		r.pdf.MultiCell(colB+colC+colD-3, lineH, desc, "", "L", false)
	}
	ex := margin + colA + colB + colC + colD
	r.fit("", fontSz, colE, unit)
	r.pdf.SetXY(ex-1, mid)
	r.pdf.CellFormat(colE, lineH, unit, "", 0, "R", false, 0, "")
	r.fit("", fontSz, colF, amount)
	r.pdf.SetXY(ex+colE-1, mid)
	r.pdf.CellFormat(colF, lineH, amount, "", 0, "R", false, 0, "")
}

// watermark stamps a faint diagonal word across the page.
func (r *renderer) watermark(word string) {
	r.pdf.SetAlpha(0.15, "Normal")
	r.pdf.SetTextColor(200, 0, 0)
	r.font("B", 110)
	r.pdf.TransformBegin()
	r.pdf.TransformRotate(40, pageW/2, pageH/2)
	w := r.pdf.GetStringWidth(word)
	r.pdf.Text((pageW-w)/2, pageH/2+15, word)
	r.pdf.TransformEnd()
	r.pdf.SetAlpha(1, "Normal")
	r.pdf.SetTextColor(0, 0, 0)
}

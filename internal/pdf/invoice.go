package pdf

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/johnfercher/maroto/v2"
	"github.com/johnfercher/maroto/v2/pkg/components/col"
	"github.com/johnfercher/maroto/v2/pkg/components/line"
	"github.com/johnfercher/maroto/v2/pkg/components/row"
	"github.com/johnfercher/maroto/v2/pkg/components/text"
	"github.com/johnfercher/maroto/v2/pkg/config"
	"github.com/johnfercher/maroto/v2/pkg/consts/align"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/props"
)

const (
	InvoiceRenderer   = "invoice"
	InvoiceTemplateID = "invoice_basic_v1"
)

type InvoiceData struct {
	InvoiceNumber string        `json:"invoice_number"`
	InvoiceDate   string        `json:"invoice_date"`
	DueDate       string        `json:"due_date"`
	Seller        Party         `json:"seller"`
	Buyer         Party         `json:"buyer"`
	Items         []InvoiceItem `json:"items"`
	TaxRate       float64       `json:"tax_rate"`
	Notes         string        `json:"notes"`
}

type Party struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Phone   string `json:"phone"`
	Address string `json:"address"`
}

type InvoiceItem struct {
	Description string  `json:"description"`
	Quantity    int     `json:"quantity"`
	UnitPrice   float64 `json:"unit_price"`
}

func ValidateInvoiceData(data InvoiceData) error {
	if strings.TrimSpace(data.InvoiceNumber) == "" {
		return errors.New("invoice_number is required")
	}
	if strings.TrimSpace(data.InvoiceDate) == "" {
		return errors.New("invoice_date is required")
	}
	if strings.TrimSpace(data.DueDate) == "" {
		return errors.New("due_date is required")
	}
	if strings.TrimSpace(data.Seller.Name) == "" {
		return errors.New("seller.name is required")
	}
	if strings.TrimSpace(data.Buyer.Name) == "" {
		return errors.New("buyer.name is required")
	}
	if len(data.Items) == 0 {
		return errors.New("items must contain at least one item")
	}
	if len(data.Items) > 100 {
		return errors.New("items cannot contain more than 100 items")
	}
	if data.TaxRate < 0 || data.TaxRate > 1 {
		return errors.New("tax_rate must be between 0 and 1")
	}
	for i, item := range data.Items {
		if strings.TrimSpace(item.Description) == "" {
			return fmt.Errorf("items[%d].description is required", i)
		}
		if item.Quantity <= 0 {
			return fmt.Errorf("items[%d].quantity must be greater than 0", i)
		}
		if item.UnitPrice < 0 || math.IsNaN(item.UnitPrice) || math.IsInf(item.UnitPrice, 0) {
			return fmt.Errorf("items[%d].unit_price must be a valid non-negative number", i)
		}
	}
	return nil
}

func RenderInvoice(ctx context.Context, data InvoiceData) ([]byte, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	pdf, err := buildInvoicePDF(data)
	if err != nil {
		return nil, err
	}
	document, err := pdf.Generate()
	if err != nil {
		return nil, err
	}

	return document.GetBytes(), nil
}

func buildInvoicePDF(data InvoiceData) (core.Maroto, error) {
	cfg := config.NewBuilder().
		WithLeftMargin(12).
		WithRightMargin(12).
		WithTopMargin(12).
		WithPageNumber().
		Build()

	m := maroto.New(cfg)

	if err := m.RegisterHeader(pageHeader(data.Seller)); err != nil {
		return nil, fmt.Errorf("register header: %w", err)
	}

	if err := m.RegisterFooter(pageFooter()); err != nil {
		return nil, fmt.Errorf("register footer: %w", err)
	}

	m.AddRows(invoiceTitle())
	m.AddRow(5, col.New(12))
	m.AddRows(billingDetails(data)...)
	m.AddRow(6, col.New(12))
	m.AddRows(itemsTable(data.Items, data.TaxRate)...)
	m.AddRow(8, col.New(12))
	m.AddRows(notes(data.Notes)...)

	return m, nil
}

func pageHeader(seller Party) core.Row {
	return row.New(18).Add(
		col.New(6).Add(
			text.New(valueOrDefault(seller.Name, "GoGetPDF"), props.Text{Top: 2, Size: 14, Style: fontstyle.Bold, Color: slate()}),
			text.New(valueOrDefault(seller.Address, "123 Example Road, Kolkata"), props.Text{Top: 9, Size: 8, Color: gray()}),
		),
		col.New(6).Add(
			text.New(valueOrDefault(seller.Email, "hello@example.com"), props.Text{Top: 3, Size: 8, Align: align.Right, Color: gray()}),
			text.New(valueOrDefault(seller.Phone, "+91 98765 43210"), props.Text{Top: 8, Size: 8, Align: align.Right, Color: gray()}),
		),
	)
}

func pageFooter() core.Row {
	return row.New(12).Add(
		col.New(12).Add(
			line.New(),
			text.New("Generated with Go and Maroto", props.Text{Top: 4, Size: 8, Align: align.Center, Color: gray()}),
		),
	)
}

func invoiceTitle() core.Row {
	return row.New(20).Add(
		col.New(12).Add(
			text.New("Invoice", props.Text{Top: 4, Size: 22, Style: fontstyle.Bold, Align: align.Center, Color: slate()}),
		),
	)
}

func billingDetails(data InvoiceData) []core.Row {
	return []core.Row{
		row.New(8).Add(
			text.NewCol(6, "Bill To", props.Text{Style: fontstyle.Bold, Size: 9, Color: slate()}),
			text.NewCol(6, "Invoice # "+data.InvoiceNumber, props.Text{Style: fontstyle.Bold, Size: 9, Align: align.Right, Color: slate()}),
		),
		row.New(6).Add(
			text.NewCol(6, data.Buyer.Name, props.Text{Size: 9, Color: gray()}),
			text.NewCol(6, "Date: "+data.InvoiceDate, props.Text{Size: 9, Align: align.Right, Color: gray()}),
		),
		row.New(6).Add(
			text.NewCol(6, valueOrDefault(data.Buyer.Address, "Address not provided"), props.Text{Size: 9, Color: gray()}),
			text.NewCol(6, "Due: "+data.DueDate, props.Text{Size: 9, Align: align.Right, Color: gray()}),
		),
	}
}

func itemsTable(items []InvoiceItem, taxRate float64) []core.Row {
	rows := []core.Row{
		row.New(8).Add(
			text.NewCol(6, "Description", tableText(props.Text{Top: 2, Style: fontstyle.Bold, Size: 9, Color: &props.WhiteColor})),
			text.NewCol(2, "Qty", tableText(props.Text{Top: 2, Style: fontstyle.Bold, Size: 9, Align: align.Center, Color: &props.WhiteColor})),
			text.NewCol(2, "Unit", tableText(props.Text{Top: 2, Style: fontstyle.Bold, Size: 9, Align: align.Right, Color: &props.WhiteColor})),
			text.NewCol(2, "Amount", tableText(props.Text{Top: 2, Style: fontstyle.Bold, Size: 9, Align: align.Right, Color: &props.WhiteColor})),
		).WithStyle(&props.Cell{BackgroundColor: slate()}),
	}

	var subtotal float64
	for i, item := range items {
		amount := float64(item.Quantity) * item.UnitPrice
		subtotal += amount

		r := row.New(7).Add(
			text.NewCol(6, item.Description, tableText(props.Text{Top: 2, Size: 9, Color: slate()})),
			text.NewCol(2, fmt.Sprintf("%d", item.Quantity), tableText(props.Text{Top: 2, Size: 9, Align: align.Center, Color: slate()})),
			text.NewCol(2, money(item.UnitPrice), tableText(props.Text{Top: 2, Size: 9, Align: align.Right, Color: slate()})),
			text.NewCol(2, money(amount), tableText(props.Text{Top: 2, Size: 9, Align: align.Right, Color: slate()})),
		)

		if i%2 == 0 {
			r.WithStyle(&props.Cell{BackgroundColor: lightGray()})
		}

		rows = append(rows, r)
	}

	tax := subtotal * taxRate
	total := subtotal + tax

	rows = append(rows,
		totalRow("Subtotal", subtotal, false),
		totalRow(fmt.Sprintf("Tax %.2f%%", taxRate*100), tax, false),
		totalRow("Total", total, true),
	)

	return rows
}

func totalRow(label string, amount float64, emphasized bool) core.Row {
	style := fontstyle.Normal
	background := &props.Color{Red: 255, Green: 255, Blue: 255}
	textColor := slate()
	if emphasized {
		style = fontstyle.Bold
		background = paleBlue()
	}

	return row.New(8).Add(
		col.New(8),
		text.NewCol(2, label, tableText(props.Text{Top: 2, Size: 9, Style: style, Align: align.Right, Color: textColor})),
		text.NewCol(2, money(amount), tableText(props.Text{Top: 2, Size: 9, Style: style, Align: align.Right, Color: textColor})),
	).WithStyle(&props.Cell{BackgroundColor: background})
}

func notes(note string) []core.Row {
	return []core.Row{
		row.New(8).Add(text.NewCol(12, "Notes", props.Text{Style: fontstyle.Bold, Size: 9, Color: slate()})),
		row.New(10).Add(text.NewCol(12, valueOrDefault(note, "Payment is due within the agreed terms. Thank you for your business."), props.Text{Size: 9, Color: gray()})),
	}
}

func SampleInvoiceData() InvoiceData {
	return InvoiceData{
		InvoiceNumber: "INV-2026-001",
		InvoiceDate:   "2026-07-03",
		DueDate:       "2026-07-17",
		Seller: Party{
			Name:    "GoGetPDF",
			Email:   "hello@example.com",
			Phone:   "+91 98765 43210",
			Address: "123 Example Road, Kolkata",
		},
		Buyer: Party{
			Name:    "Acme Client Pvt. Ltd.",
			Address: "456 Client Street, Bengaluru",
		},
		Items: []InvoiceItem{
			{Description: "PDF template design", Quantity: 1, UnitPrice: 12000},
			{Description: "Maroto integration", Quantity: 1, UnitPrice: 18000},
			{Description: "Automated PDF generation workflow", Quantity: 2, UnitPrice: 7500},
		},
		TaxRate: 0.18,
		Notes:   "Payment is due within 14 days. Thank you for your business.",
	}
}

func valueOrDefault(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func money(value float64) string {
	return fmt.Sprintf("INR %.2f", value)
}

func slate() *props.Color {
	return &props.Color{Red: 35, Green: 45, Blue: 60}
}

func gray() *props.Color {
	return &props.Color{Red: 95, Green: 105, Blue: 115}
}

func lightGray() *props.Color {
	return &props.Color{Red: 242, Green: 244, Blue: 247}
}

func paleBlue() *props.Color {
	return &props.Color{Red: 225, Green: 238, Blue: 250}
}

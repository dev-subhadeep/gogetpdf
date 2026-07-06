# Recreating This Go Maroto PDF Generator

This tutorial documents how this project was created from an empty directory. Follow it to recreate the same small Go CLI app that generates an invoice-style PDF using Maroto.

## 1. Start in an empty project directory

```bash
mkdir gogetpdf
cd gogetpdf
```

This project was created in:

```bash
/var/home/subhadeep/workspace/personal/gogetpdf
```

## 2. Create the Go module

Create `go.mod`:

```go
module gogetpdf

go 1.26

require github.com/johnfercher/maroto/v2 v2.4.0
```

Maroto v2 is imported with the `/v2` module path:

```go
github.com/johnfercher/maroto/v2
```

## 3. Create the PDF generator

Create `main.go`.

The app is a command-line program with one flag:

```bash
CGO_ENABLED=1 go run -buildvcs=false ./cmd/server -mode cli -output sample.pdf
```

If `-output` is omitted, it defaults to `sample.pdf`.

The main flow is:

1. Read the output path from the CLI flag.
2. Build a Maroto PDF layout.
3. Generate the PDF document.
4. Save it to disk.

The key imports are:

```go
import (
	"flag"
	"fmt"
	"log"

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
```

Maroto uses a 12-column grid. Rows define vertical space, and columns define horizontal layout inside each row.

Example:

```go
row.New(8).Add(
	text.NewCol(6, "Description", props.Text{}),
	text.NewCol(2, "Qty", props.Text{}),
	text.NewCol(2, "Unit", props.Text{}),
	text.NewCol(2, "Amount", props.Text{}),
)
```

The column widths add up to 12.

## 4. Configure Maroto

The PDF configuration was built like this:

```go
cfg := config.NewBuilder().
	WithLeftMargin(12).
	WithRightMargin(12).
	WithTopMargin(12).
	WithPageNumber().
	Build()

m := maroto.New(cfg)
```

This sets page margins and enables page numbers.

## 5. Add header and footer

The app registers a reusable header:

```go
if err := m.RegisterHeader(pageHeader()); err != nil {
	log.Fatalf("register header: %v", err)
}
```

And a reusable footer:

```go
if err := m.RegisterFooter(pageFooter()); err != nil {
	log.Fatalf("register footer: %v", err)
}
```

The header contains company text on the left and contact info on the right. The footer contains a horizontal line and a small centered note.

## 6. Build the invoice body

The body is assembled with rows:

```go
m.AddRows(invoiceTitle())
m.AddRow(5, col.New(12))
m.AddRows(billingDetails()...)
m.AddRow(6, col.New(12))
m.AddRows(itemsTable(sampleItems())...)
m.AddRow(8, col.New(12))
m.AddRows(notes()...)
```

Important detail: functions like `billingDetails()`, `itemsTable(...)`, and `notes()` return `[]core.Row`, so they must be expanded with `...` when passed to `AddRows`.

## 7. Add invoice data

The sample line item model is:

```go
type lineItem struct {
	Description string
	Quantity    int
	UnitPrice   float64
}
```

Sample data:

```go
func sampleItems() []lineItem {
	return []lineItem{
		{Description: "PDF template design", Quantity: 1, UnitPrice: 12000},
		{Description: "Maroto integration", Quantity: 1, UnitPrice: 18000},
		{Description: "Automated PDF generation workflow", Quantity: 2, UnitPrice: 7500},
	}
}
```

The table calculates:

```go
amount := float64(item.Quantity) * item.UnitPrice
subtotal += amount
tax := subtotal * 0.18
total := subtotal + tax
```

## 8. Style the PDF

Colors are small helper functions returning `*props.Color`:

```go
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
```

Text styling uses `props.Text`:

```go
props.Text{
	Top:   2,
	Size:  9,
	Style: fontstyle.Bold,
	Align: align.Right,
	Color: slate(),
}
```

Row background styling uses `props.Cell`:

```go
row.New(8).Add(...).WithStyle(&props.Cell{
	BackgroundColor: slate(),
})
```

## 9. Resolve dependencies

Run:

```bash
go mod tidy
```

This creates or updates `go.sum` with the exact dependency checksums.

In the Codex sandbox, this command initially failed because Go tried to write to the normal build/module cache under the home directory. It was rerun with elevated permission so Go could write its cache. On a normal local machine, `go mod tidy` should work directly.

## 10. Format the code

Run:

```bash
gofmt -w main.go
```

## 11. Verify the app

Run tests:

```bash
go test ./...
```

Expected result for this project:

```text
?   	gogetpdf	[no test files]
```

Run the generator:

```bash
CGO_ENABLED=1 go run -buildvcs=false ./cmd/server -mode cli -output sample.pdf
```

Expected log:

```text
PDF generated: sample.pdf
```

This creates `sample.pdf` in the project root.

## 12. Build a binary

Optional:

```bash
CGO_ENABLED=1 go build -buildvcs=false -o gogetpdf ./cmd/server
./gogetpdf -mode cli -output invoice.pdf
```

## Final file layout

After following the steps, the project should look like this:

```text
.
├── README.md
├── docs
│   └── TUT.md
├── go.mod
├── go.sum
├── main.go
└── sample.pdf
```

`sample.pdf` is generated output. It can be deleted and recreated anytime with:

```bash
CGO_ENABLED=1 go run -buildvcs=false ./cmd/server -mode cli -output sample.pdf
```

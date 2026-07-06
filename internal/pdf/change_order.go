package pdf

import (
	"context"
	"errors"
	"fmt"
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
	ChangeOrderRenderer   = "change_order"
	ChangeOrderTemplateID = "change_order_v1"
)

type ChangeOrderData struct {
	DocumentNumber         string                    `json:"documentNumber"`
	RequestedBy            string                    `json:"requestedBy"`
	ProjectName            string                    `json:"projectName"`
	ChangeOrderID          string                    `json:"changeOrderId"`
	ProjectTitle           string                    `json:"projectTitle"`
	OrderValue             string                    `json:"orderValue"`
	ProjectAddress         string                    `json:"projectAddress"`
	Owner                  string                    `json:"owner"`
	Contractor             string                    `json:"contractor"`
	RequestDate            string                    `json:"requestDate"`
	ChangeOrderDescription string                    `json:"changeOrderDescription"`
	ChangeOrderReason      string                    `json:"changeOrderReason"`
	ScheduleImpact         ChangeOrderScheduleImpact `json:"scheduleImpact"`
	CostBreakdown          ChangeOrderCostBreakdown  `json:"costBreakdown"`
	ModifiedTasks          ChangeOrderModifiedTasks  `json:"modifiedTasks"`
	Miscellaneous          ChangeOrderMiscellaneous  `json:"miscellaneous"`
}

type ChangeOrderScheduleImpact struct {
	StartDate       string `json:"startDate"`
	NewEndDate      string `json:"newEndDate"`
	OriginalEndDate string `json:"originalEndDate"`
	AdditionalDays  int    `json:"additionalDays"`
	ImpactNotes     string `json:"impactNotes"`
}

type ChangeOrderCostBreakdown struct {
	Items    []ChangeOrderCostItem `json:"items"`
	Subtotal string                `json:"subtotal"`
	Total    string                `json:"total"`
}

type ChangeOrderCostItem struct {
	Description string `json:"description"`
	Quantity    int    `json:"quantity"`
	Unit        string `json:"unit"`
	UnitPrice   string `json:"unitPrice"`
	Amount      string `json:"amount"`
}

type ChangeOrderModifiedTasks struct {
	Items []ChangeOrderTaskItem `json:"items"`
}

type ChangeOrderTaskItem struct {
	TaskName     string `json:"taskName"`
	SerialNumber string `json:"serialNumber"`
	StartDate    string `json:"startDate"`
	EstStartDate string `json:"estStartDate"`
	EstEndDate   string `json:"estEndDate"`
}

type ChangeOrderMiscellaneous struct {
	Items []ChangeOrderMiscItem `json:"items"`
}

type ChangeOrderMiscItem struct {
	Description string `json:"description"`
	Cost        string `json:"cost"`
}

func ValidateChangeOrderData(data ChangeOrderData) error {
	required := map[string]string{
		"documentNumber":         data.DocumentNumber,
		"requestedBy":            data.RequestedBy,
		"projectName":            data.ProjectName,
		"changeOrderId":          data.ChangeOrderID,
		"projectTitle":           data.ProjectTitle,
		"orderValue":             data.OrderValue,
		"projectAddress":         data.ProjectAddress,
		"owner":                  data.Owner,
		"contractor":             data.Contractor,
		"requestDate":            data.RequestDate,
		"changeOrderDescription": data.ChangeOrderDescription,
		"changeOrderReason":      data.ChangeOrderReason,
	}
	for field, value := range required {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s is required", field)
		}
	}
	if data.ScheduleImpact.AdditionalDays < 0 {
		return errors.New("scheduleImpact.additionalDays cannot be negative")
	}
	if len(data.CostBreakdown.Items) > 100 {
		return errors.New("costBreakdown.items cannot contain more than 100 items")
	}
	for i, item := range data.CostBreakdown.Items {
		if strings.TrimSpace(item.Description) == "" {
			return fmt.Errorf("costBreakdown.items[%d].description is required", i)
		}
		if item.Quantity <= 0 {
			return fmt.Errorf("costBreakdown.items[%d].quantity must be greater than 0", i)
		}
	}
	if len(data.ModifiedTasks.Items) > 100 {
		return errors.New("modifiedTasks.items cannot contain more than 100 items")
	}
	if len(data.Miscellaneous.Items) > 100 {
		return errors.New("miscellaneous.items cannot contain more than 100 items")
	}
	return nil
}

func RenderChangeOrder(ctx context.Context, data ChangeOrderData) ([]byte, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	pdf, err := buildChangeOrderPDF(data)
	if err != nil {
		return nil, err
	}
	document, err := pdf.Generate()
	if err != nil {
		return nil, err
	}
	return document.GetBytes(), nil
}

func buildChangeOrderPDF(data ChangeOrderData) (core.Maroto, error) {
	cfg := config.NewBuilder().
		WithLeftMargin(12).
		WithRightMargin(12).
		WithTopMargin(12).
		WithPageNumber().
		Build()

	m := maroto.New(cfg)
	if err := m.RegisterFooter(changeOrderFooter()); err != nil {
		return nil, fmt.Errorf("register footer: %w", err)
	}

	m.AddRows(changeOrderTitle(data)...)
	m.AddRow(4, col.New(12))
	m.AddRows(changeOrderProjectDetails(data)...)
	m.AddRow(5, col.New(12))
	m.AddRows(changeOrderNarrative(data)...)
	m.AddRow(5, col.New(12))
	m.AddRows(changeOrderSchedule(data.ScheduleImpact)...)
	m.AddRow(5, col.New(12))
	m.AddRows(changeOrderCostTable(data.CostBreakdown)...)
	m.AddRow(5, col.New(12))
	m.AddRows(changeOrderTaskTable(data.ModifiedTasks.Items)...)
	m.AddRow(5, col.New(12))
	m.AddRows(changeOrderMiscTable(data.Miscellaneous.Items)...)
	m.AddRow(8, col.New(12))
	m.AddRows(changeOrderApprovals(data)...)

	return m, nil
}

func changeOrderTitle(data ChangeOrderData) []core.Row {
	return []core.Row{
		row.New(15).Add(
			text.NewCol(7, "Change Order", props.Text{Top: 2, Size: 22, Style: fontstyle.Bold, Color: slate()}),
			text.NewCol(5, "Document # "+data.DocumentNumber, props.Text{Top: 4, Size: 10, Style: fontstyle.Bold, Align: align.Right, Color: gray()}),
		),
		row.New(8).Add(
			text.NewCol(7, data.ProjectName, props.Text{Size: 10, Style: fontstyle.Bold, Color: gray()}),
			text.NewCol(5, "Request Date: "+data.RequestDate, props.Text{Size: 9, Align: align.Right, Color: gray()}),
		),
	}
}

func changeOrderProjectDetails(data ChangeOrderData) []core.Row {
	rows := []core.Row{sectionHeader("Project Information")}
	pairs := [][4]string{
		{"Project Title", data.ProjectTitle, "Change Order ID", data.ChangeOrderID},
		{"Requested By", data.RequestedBy, "Order Value", data.OrderValue},
		{"Owner", data.Owner, "Contractor", data.Contractor},
		{"Project Address", data.ProjectAddress, "", ""},
	}
	for _, pair := range pairs {
		rows = append(rows, detailPairRow(pair[0], pair[1], pair[2], pair[3]))
	}
	return rows
}

func changeOrderNarrative(data ChangeOrderData) []core.Row {
	return []core.Row{
		sectionHeader("Change Description"),
		narrativeRow(data.ChangeOrderDescription),
		sectionHeader("Reason For Change"),
		narrativeRow(data.ChangeOrderReason),
	}
}

func changeOrderSchedule(impact ChangeOrderScheduleImpact) []core.Row {
	rows := []core.Row{
		sectionHeader("Schedule Impact"),
		row.New(8).Add(
			tableHeaderCol(3, "Start Date", align.Left),
			tableHeaderCol(3, "Original End", align.Left),
			tableHeaderCol(3, "New End", align.Left),
			tableHeaderCol(3, "Additional Days", align.Right),
		).WithStyle(&props.Cell{BackgroundColor: slate()}),
		row.New(8).Add(
			text.NewCol(3, valueOrDefault(impact.StartDate, "-"), tableText(props.Text{Top: 2, Size: 8, Color: slate()})),
			text.NewCol(3, valueOrDefault(impact.OriginalEndDate, "-"), tableText(props.Text{Top: 2, Size: 8, Color: slate()})),
			text.NewCol(3, valueOrDefault(impact.NewEndDate, "-"), tableText(props.Text{Top: 2, Size: 8, Color: slate()})),
			text.NewCol(3, fmt.Sprintf("%d", impact.AdditionalDays), tableText(props.Text{Top: 2, Size: 8, Align: align.Right, Color: slate()})),
		).WithStyle(&props.Cell{BackgroundColor: lightGray()}),
	}
	if strings.TrimSpace(impact.ImpactNotes) != "" {
		rows = append(rows, row.New(10).Add(text.NewCol(12, "Notes: "+impact.ImpactNotes, props.Text{Top: 2, Size: 8, Color: gray()})))
	}
	return rows
}

func changeOrderCostTable(costs ChangeOrderCostBreakdown) []core.Row {
	rows := []core.Row{
		sectionHeader("Cost Breakdown"),
		row.New(8).Add(
			tableHeaderCol(5, "Description", align.Left),
			tableHeaderCol(1, "Qty", align.Center),
			tableHeaderCol(2, "Unit", align.Left),
			tableHeaderCol(2, "Unit Price", align.Right),
			tableHeaderCol(2, "Amount", align.Right),
		).WithStyle(&props.Cell{BackgroundColor: slate()}),
	}
	for i, item := range costs.Items {
		r := row.New(8).Add(
			text.NewCol(5, item.Description, tableText(props.Text{Top: 2, Size: 8, Color: slate()})),
			text.NewCol(1, fmt.Sprintf("%d", item.Quantity), tableText(props.Text{Top: 2, Size: 8, Align: align.Center, Color: slate()})),
			text.NewCol(2, item.Unit, tableText(props.Text{Top: 2, Size: 8, Color: slate()})),
			text.NewCol(2, item.UnitPrice, tableText(props.Text{Top: 2, Size: 8, Align: align.Right, Color: slate()})),
			text.NewCol(2, item.Amount, tableText(props.Text{Top: 2, Size: 8, Align: align.Right, Color: slate()})),
		)
		if i%2 == 0 {
			r.WithStyle(&props.Cell{BackgroundColor: lightGray()})
		}
		rows = append(rows, r)
	}
	rows = append(rows,
		textAmountRow("Subtotal", costs.Subtotal, false),
		textAmountRow("Total", costs.Total, true),
	)
	return rows
}

func changeOrderTaskTable(items []ChangeOrderTaskItem) []core.Row {
	rows := []core.Row{
		sectionHeader("Modified Tasks"),
		row.New(8).Add(
			tableHeaderCol(4, "Task", align.Left),
			tableHeaderCol(2, "Serial", align.Left),
			tableHeaderCol(2, "Start", align.Left),
			tableHeaderCol(2, "Est. Start", align.Left),
			tableHeaderCol(2, "Est. End", align.Left),
		).WithStyle(&props.Cell{BackgroundColor: slate()}),
	}
	if len(items) == 0 {
		return append(rows, emptyTableRow("No modified tasks."))
	}
	for i, item := range items {
		r := row.New(8).Add(
			text.NewCol(4, item.TaskName, tableText(props.Text{Top: 2, Size: 8, Color: slate()})),
			text.NewCol(2, item.SerialNumber, tableText(props.Text{Top: 2, Size: 8, Color: slate()})),
			text.NewCol(2, item.StartDate, tableText(props.Text{Top: 2, Size: 8, Color: slate()})),
			text.NewCol(2, item.EstStartDate, tableText(props.Text{Top: 2, Size: 8, Color: slate()})),
			text.NewCol(2, item.EstEndDate, tableText(props.Text{Top: 2, Size: 8, Color: slate()})),
		)
		if i%2 == 0 {
			r.WithStyle(&props.Cell{BackgroundColor: lightGray()})
		}
		rows = append(rows, r)
	}
	return rows
}

func changeOrderMiscTable(items []ChangeOrderMiscItem) []core.Row {
	rows := []core.Row{
		sectionHeader("Miscellaneous"),
		row.New(8).Add(
			tableHeaderCol(10, "Description", align.Left),
			tableHeaderCol(2, "Cost", align.Right),
		).WithStyle(&props.Cell{BackgroundColor: slate()}),
	}
	if len(items) == 0 {
		return append(rows, emptyTableRow("No miscellaneous items."))
	}
	for i, item := range items {
		r := row.New(8).Add(
			text.NewCol(10, item.Description, tableText(props.Text{Top: 2, Size: 8, Color: slate()})),
			text.NewCol(2, item.Cost, tableText(props.Text{Top: 2, Size: 8, Align: align.Right, Color: slate()})),
		)
		if i%2 == 0 {
			r.WithStyle(&props.Cell{BackgroundColor: lightGray()})
		}
		rows = append(rows, r)
	}
	return rows
}

func changeOrderApprovals(data ChangeOrderData) []core.Row {
	return []core.Row{
		sectionHeader("Approval"),
		row.New(10).Add(
			text.NewCol(6, "Owner: "+data.Owner, props.Text{Size: 8, Color: gray()}),
			text.NewCol(6, "Contractor: "+data.Contractor, props.Text{Size: 8, Align: align.Right, Color: gray()}),
		),
		row.New(15).Add(
			col.New(5).Add(line.New()),
			col.New(2),
			col.New(5).Add(line.New()),
		),
		row.New(6).Add(
			text.NewCol(5, "Owner Signature / Date", props.Text{Size: 7, Color: gray()}),
			col.New(2),
			text.NewCol(5, "Contractor Signature / Date", props.Text{Size: 7, Align: align.Right, Color: gray()}),
		),
	}
}

func sectionHeader(title string) core.Row {
	return row.New(8).Add(
		text.NewCol(12, title, props.Text{Top: 2, Size: 10, Style: fontstyle.Bold, Color: slate()}),
	)
}

func detailPairRow(leftLabel, leftValue, rightLabel, rightValue string) core.Row {
	return row.New(8).Add(
		text.NewCol(2, leftLabel, props.Text{Top: 2, Size: 8, Style: fontstyle.Bold, Color: slate()}),
		text.NewCol(4, valueOrDefault(leftValue, "-"), props.Text{Top: 2, Size: 8, Color: gray()}),
		text.NewCol(2, rightLabel, props.Text{Top: 2, Size: 8, Style: fontstyle.Bold, Color: slate()}),
		text.NewCol(4, rightValue, props.Text{Top: 2, Size: 8, Align: align.Right, Color: gray()}),
	)
}

func narrativeRow(value string) core.Row {
	return row.New(12).Add(
		text.NewCol(12, valueOrDefault(value, "-"), props.Text{Top: 2, Size: 8, Color: gray()}),
	)
}

func tableHeaderCol(size int, label string, alignment align.Type) core.Col {
	return text.NewCol(size, label, tableText(props.Text{Top: 2, Size: 8, Style: fontstyle.Bold, Align: alignment, Color: &props.WhiteColor}))
}

func textAmountRow(label, amount string, emphasized bool) core.Row {
	style := fontstyle.Normal
	background := &props.Color{Red: 255, Green: 255, Blue: 255}
	if emphasized {
		style = fontstyle.Bold
		background = paleBlue()
	}
	return row.New(8).Add(
		col.New(8),
		text.NewCol(2, label, tableText(props.Text{Top: 2, Size: 8, Style: style, Align: align.Right, Color: slate()})),
		text.NewCol(2, valueOrDefault(amount, "-"), tableText(props.Text{Top: 2, Size: 8, Style: style, Align: align.Right, Color: slate()})),
	).WithStyle(&props.Cell{BackgroundColor: background})
}

func emptyTableRow(message string) core.Row {
	return row.New(8).Add(
		text.NewCol(12, message, tableText(props.Text{Top: 2, Size: 8, Color: gray()})),
	).WithStyle(&props.Cell{BackgroundColor: lightGray()})
}

func changeOrderFooter() core.Row {
	return row.New(12).Add(
		col.New(12).Add(
			line.New(),
			text.New("Generated with GoGetPDF", props.Text{Top: 4, Size: 8, Align: align.Center, Color: gray()}),
		),
	)
}

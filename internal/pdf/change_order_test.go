package pdf

import (
	"context"
	"testing"
)

func TestRenderChangeOrder(t *testing.T) {
	data := ChangeOrderData{
		DocumentNumber:         "1234567890",
		RequestedBy:            "B Smart Builders, LLC",
		ProjectName:            "Kitchen Remodel",
		ChangeOrderID:          "1234567890",
		ProjectTitle:           "Kitchen Remodel",
		OrderValue:             "$10,000",
		ProjectAddress:         "2728 Miro Ct, Fort Worth, TX 76107",
		Owner:                  "Chris and Leigh Mang",
		Contractor:             "B Smart Builders, LLC",
		RequestDate:            "2025-08-18",
		ChangeOrderDescription: "Change Order Description",
		ChangeOrderReason:      "Change Order Reason",
		ScheduleImpact: ChangeOrderScheduleImpact{
			StartDate:       "2025-08-12",
			NewEndDate:      "2025-08-20",
			OriginalEndDate: "2025-08-18",
			AdditionalDays:  2,
			ImpactNotes:     "Impact Notes",
		},
		CostBreakdown: ChangeOrderCostBreakdown{
			Items: []ChangeOrderCostItem{
				{Description: "Description", Quantity: 1, Unit: "unit", UnitPrice: "$100", Amount: "$100"},
			},
			Subtotal: "$100",
			Total:    "$110",
		},
		ModifiedTasks: ChangeOrderModifiedTasks{
			Items: []ChangeOrderTaskItem{
				{TaskName: "Task Name", SerialNumber: "1234567890", StartDate: "2025-08-18", EstStartDate: "2025-08-18", EstEndDate: "2025-08-18"},
			},
		},
		Miscellaneous: ChangeOrderMiscellaneous{
			Items: []ChangeOrderMiscItem{
				{Description: "Description", Cost: "$100"},
			},
		},
	}

	if err := ValidateChangeOrderData(data); err != nil {
		t.Fatalf("ValidateChangeOrderData() error = %v", err)
	}
	bytes, err := RenderChangeOrder(context.Background(), data)
	if err != nil {
		t.Fatalf("RenderChangeOrder() error = %v", err)
	}
	if len(bytes) == 0 {
		t.Fatal("RenderChangeOrder() returned empty PDF")
	}
}

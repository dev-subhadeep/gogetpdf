package pdf

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/johnfercher/maroto/v2/pkg/props"
)

const tableCellXPadding = 1.5

func tableText(p props.Text) props.Text {
	p.Left = tableCellXPadding
	p.Right = tableCellXPadding
	return p
}

func ValidateRendererData(renderer string, raw json.RawMessage) error {
	switch renderer {
	case InvoiceRenderer:
		var data InvoiceData
		if err := json.Unmarshal(raw, &data); err != nil {
			return fmt.Errorf("decode invoice data: %w", err)
		}
		return ValidateInvoiceData(data)
	case ChangeOrderRenderer:
		var data ChangeOrderData
		if err := json.Unmarshal(raw, &data); err != nil {
			return fmt.Errorf("decode change order data: %w", err)
		}
		return ValidateChangeOrderData(data)
	default:
		return fmt.Errorf("unsupported renderer %q", renderer)
	}
}

func RenderByRenderer(ctx context.Context, renderer string, raw json.RawMessage) ([]byte, error) {
	switch renderer {
	case InvoiceRenderer:
		var data InvoiceData
		if err := json.Unmarshal(raw, &data); err != nil {
			return nil, fmt.Errorf("decode invoice data: %w", err)
		}
		return RenderInvoice(ctx, data)
	case ChangeOrderRenderer:
		var data ChangeOrderData
		if err := json.Unmarshal(raw, &data); err != nil {
			return nil, fmt.Errorf("decode change order data: %w", err)
		}
		return RenderChangeOrder(ctx, data)
	default:
		return nil, fmt.Errorf("unsupported renderer %q", renderer)
	}
}

package aitrend

import (
	"context"
	"errors"
)

const (
	qwenQueryShapeModel      = "qwen-plus"
	qwenQueryShapeFlashModel = "qwen3.7-flash"
)

var errUnsupportedQueryShapeModel = errors.New("unsupported query-shape model")

type queryShapeModelContextKey struct{}

func normalizeQueryShapeModel(model string) string {
	switch model {
	case qwenQueryShapeModel, qwenQueryShapeFlashModel:
		return model
	default:
		return ""
	}
}

// WithQueryShapeModel attaches a closed comparison model selection to one
// controlled request. Normal trend requests never call this function and
// therefore retain the Plus default.
func WithQueryShapeModel(ctx context.Context, model string) (context.Context, error) {
	if model == "" {
		model = qwenQueryShapeModel
	}
	if normalizeQueryShapeModel(model) == "" {
		return nil, errUnsupportedQueryShapeModel
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, queryShapeModelContextKey{}, model), nil
}

// QueryShapeModelFromContext returns the fixed model for a controlled
// comparison request, or the normal Plus default for every other request.
func QueryShapeModelFromContext(ctx context.Context) string {
	if ctx != nil {
		if model, ok := ctx.Value(queryShapeModelContextKey{}).(string); ok && normalizeQueryShapeModel(model) != "" {
			return model
		}
	}
	return qwenQueryShapeModel
}

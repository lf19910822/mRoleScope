package aitrend

import (
	"context"
	"errors"
	"strings"
)

type queryShapeProfileContextKey struct{}

var errUnsupportedQueryShapeProfile = errors.New("unsupported query-shape profile")

// WithQueryShapeProfile attaches an operator-supplied profile identifier to a
// single controlled DEBUG/evaluation request. The Qwen provider resolves it
// against its root-owned registry and rejects unknown or incompatible IDs.
// Normal trend traffic never calls this function.
func WithQueryShapeProfile(ctx context.Context, profileID string) (context.Context, error) {
	profileID = strings.TrimSpace(profileID)
	if ctx == nil {
		ctx = context.Background()
	}
	if len(profileID) > 64 {
		return nil, errUnsupportedQueryShapeProfile
	}
	return context.WithValue(ctx, queryShapeProfileContextKey{}, profileID), nil
}

func queryShapeProfileFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	profileID, _ := ctx.Value(queryShapeProfileContextKey{}).(string)
	return strings.TrimSpace(profileID)
}

// QueryShapeProfileFromContext exposes only the bounded comparison profile ID
// carried by an already authorized internal context. It performs no selection
// or registry lookup and is used by the DEBUG transport test seam.
func QueryShapeProfileFromContext(ctx context.Context) string {
	return queryShapeProfileFromContext(ctx)
}

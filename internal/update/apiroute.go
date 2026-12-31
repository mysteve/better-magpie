package update

import (
	"context"
	"errors"
)

// busyErr reports whether err is a host's busy answer (busyStatus), not
// a connection that broke.
func busyErr(err error) bool {
	var s statusError
	return errors.As(err, &s)
}

// viaAPIKey marks a try made through GitHub's API route: no mirror, and
// the file asked for as bytes (Accept: application/octet-stream) rather
// than its description.
type viaAPIKey struct{}

func withAPIRoute(ctx context.Context) context.Context {
	return context.WithValue(ctx, viaAPIKey{}, true)
}

func onAPIRoute(ctx context.Context) bool {
	v, _ := ctx.Value(viaAPIKey{}).(bool)
	return v
}

package apperr

import (
	"context"
	"errors"
)

// StatusClientClosedRequest is the status of a request whose client went away before the answer (nginx's 499).
const StatusClientClosedRequest = 499

// ClientGone reports whether err only says the request was cancelled because its client went away: err is
// context.Canceled and the request's own context is cancelled. A timeout (context.DeadlineExceeded, an
// http.Client's Timeout) is never this, so a slow upstream still fails the request.
func ClientGone(ctx context.Context, err error) bool {
	return errors.Is(err, context.Canceled) && errors.Is(ctx.Err(), context.Canceled)
}

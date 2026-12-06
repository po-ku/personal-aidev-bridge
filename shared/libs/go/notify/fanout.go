package notify

import (
	"context"
	"errors"
)

// FanOut delivers each Event to every non-nil Notifier.
// Failures do not stop later notifiers; errors are joined.
type FanOut []Notifier

// Notify implements Notifier.
func (f FanOut) Notify(ctx context.Context, ev Event) error {
	var errs []error
	for _, n := range f {
		if n == nil {
			continue
		}
		if err := n.Notify(ctx, ev); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

package transaction

import "context"

// UnitOfWork runs repository operations as a single transaction.
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

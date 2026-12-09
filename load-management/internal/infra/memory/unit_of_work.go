package memory

import (
	"context"
	"sync"

	"loadmanagement/internal/application/transaction"
)

// unitOfWork serialises transactions with a mutex: a read-modify-write on the
// station can never interleave with another one, so no update is lost and two
// simultaneous events are applied one after the other.
// Rollback is free: a transaction works on a copy and only Save publishes it.
type unitOfWork struct {
	mu sync.Mutex
}

// NewUnitOfWork instantiates an in-memory unit of work.
func NewUnitOfWork() transaction.UnitOfWork {
	return &unitOfWork{}
}

// Do runs fn as a transaction. Do must not be nested.
func (u *unitOfWork) Do(ctx context.Context, fn func(ctx context.Context) error) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	return fn(ctx)
}

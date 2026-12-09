package memory

import (
	"context"
	"sync"
	"testing"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnitOfWork_ReturnsTheTransactionError(t *testing.T) {
	mockErr := gofakeit.Error()
	err := NewUnitOfWork().Do(context.Background(), func(context.Context) error { return mockErr })
	require.ErrorIs(t, err, mockErr)
}

// Concurrent read-modify-write transactions must never lose an update (run with -race).
func TestUnitOfWork_SerialisesTransactions(t *testing.T) {
	uow := NewUnitOfWork()
	counter := 0

	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			_ = uow.Do(context.Background(), func(context.Context) error {
				value := counter // read
				counter = value + 1
				return nil
			})
		})
	}
	wg.Wait()

	assert.Equal(t, 100, counter)
}

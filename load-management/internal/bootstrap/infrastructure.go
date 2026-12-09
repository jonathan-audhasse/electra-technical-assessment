package bootstrap

import (
	"loadmanagement/internal/application/transaction"
	"loadmanagement/internal/domain/repository"
	"loadmanagement/internal/infra/memory"
)

// Infrastructure holds the driven adapters the applications depend on.
type Infrastructure struct {
	Repos *repository.Repositories
	UoW   transaction.UnitOfWork
}

// NewInfrastructure instantiates the infrastructure (in memory: nothing to connect to).
func NewInfrastructure() *Infrastructure {
	return &Infrastructure{
		Repos: memory.NewRepositories(),
		UoW:   memory.NewUnitOfWork(),
	}
}

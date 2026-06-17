package proxies

import "context"

type Provider interface {
	List(ctx context.Context) ([]Service, error)
	Get(ctx context.Context, id string) (Service, error)
	Create(ctx context.Context, s Service) (Service, error)
	Update(ctx context.Context, s Service) (Service, error)
	Delete(ctx context.Context, id string) error
}

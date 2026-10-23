package graph

import (
	"context"
	"time"

	"github.com/graph-gophers/dataloader/v7"

	"graphql_gateway/internal/clients"
)

type ProductFetcher interface {
	GetMany(ctx context.Context, ids []string) ([]clients.Product, error)
}

// one set of loaders per request, so the cache can't leak between users
type Loaders struct {
	Product *dataloader.Loader[string, clients.Product]
}

func NewLoaders(catalog ProductFetcher) *Loaders {
	return &Loaders{
		// everything queued in the wait window goes out as one ?ids= call
		Product: dataloader.NewBatchedLoader(
			productBatchFn(catalog),
			dataloader.WithWait[string, clients.Product](2*time.Millisecond),
			dataloader.WithBatchCapacity[string, clients.Product](clients.CatalogBatchSize),
		),
	}
}

func productBatchFn(catalog ProductFetcher) dataloader.BatchFunc[string, clients.Product] {
	return func(ctx context.Context, ids []string) []*dataloader.Result[clients.Product] {
		results := make([]*dataloader.Result[clients.Product], len(ids))

		products, err := catalog.GetMany(ctx, ids)
		if err != nil {
			for i := range results {
				results[i] = &dataloader.Result[clients.Product]{Error: toGraphQLError(err)}
			}
			return results
		}

		byID := make(map[string]clients.Product, len(products))
		for _, p := range products {
			byID[p.ID] = p
		}
		// the loader wants results in key order
		for i, id := range ids {
			if p, ok := byID[id]; ok {
				results[i] = &dataloader.Result[clients.Product]{Data: p}
			} else {
				results[i] = &dataloader.Result[clients.Product]{Error: newError("product "+id+" not found in catalog", "NOT_FOUND")}
			}
		}
		return results
	}
}

type loadersKey struct{}

func WithLoaders(ctx context.Context, l *Loaders) context.Context {
	return context.WithValue(ctx, loadersKey{}, l)
}

func loadersFrom(ctx context.Context) *Loaders {
	return ctx.Value(loadersKey{}).(*Loaders)
}

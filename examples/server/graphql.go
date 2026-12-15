package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync/atomic"

	"github.com/Waterkyuu/soroi"
	"github.com/graphql-go/graphql"
)

// brandBatch simulates one directory query for all distinct brand IDs on a page.
func (c *catalog) brandBatch(ctx context.Context, ids []string) (map[string]soroi.BatchResult[string], error) {
	rows := make(map[string]soroi.BatchResult[string], len(ids))
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name, ok := c.brands[id]
		if !ok {
			rows[id] = soroi.BatchResult[string]{Err: errors.New("unknown brand")}
			continue
		}
		rows[id] = soroi.BatchResult[string]{Data: name}
	}
	return rows, nil
}

// brandLoader collects the selected brand fields for a single GraphQL request.
type brandLoader struct {
	// batcher deduplicates IDs and restores card order after the bulk query.
	batcher *soroi.Batcher[string, string]
	// ids contains one entry per selected brand field.
	ids []string
	// results belongs to the deferred field resolvers of this operation.
	results []soroi.BatchResult[string]
}

// resolveBrand registers a brand lookup only if the caller selected this field.
func resolveBrand(p graphql.ResolveParams) (any, error) {
	loader := p.Info.RootValue.(map[string]any)["loader"].(*brandLoader)
	index := len(loader.ids)
	loader.ids = append(loader.ids, p.Source.(listing).brandID)
	// graphql-go evaluates deferred functions serially after visiting sibling fields.
	// The first one can dispatch the entire list without a timer per resolver.
	return func() (any, error) {
		if loader.results == nil {
			loader.results = loader.batcher.LoadMany(p.Context, loader.ids)
		}
		result := loader.results[index]
		return result.Data, result.Err
	}, nil
}

// related returns other boards in catalog order without fetching their full detail pages.
func (c *catalog) related(p graphql.ResolveParams) (any, error) {
	sku := p.Args["sku"].(string)
	if _, ok := c.lookup(sku); !ok {
		return nil, errors.New("unknown product")
	}
	cards := make([]listing, 0, len(c.products)-1)
	for _, card := range c.products {
		if card.SKU != sku {
			cards = append(cards, card)
		}
	}
	return cards, nil
}

// cardSchema exposes public recommendation fields while keeping internal brand IDs private.
func (c *catalog) cardSchema() graphql.Schema {
	card := graphql.NewObject(graphql.ObjectConfig{
		Name: "Product",
		Fields: graphql.Fields{
			"sku":   {Type: graphql.NewNonNull(graphql.String)},
			"name":  {Type: graphql.NewNonNull(graphql.String)},
			"brand": {Type: graphql.String, Resolve: resolveBrand},
		},
	})
	query := graphql.NewObject(graphql.ObjectConfig{
		Name: "Query",
		Fields: graphql.Fields{
			"related": {
				Type:    graphql.NewList(graphql.NewNonNull(card)),
				Args:    graphql.FieldConfigArgument{"sku": {Type: graphql.NewNonNull(graphql.String)}},
				Resolve: c.related,
			},
		},
	})
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: query})
	if err != nil {
		panic(err)
	}
	return schema
}

// graphQL shares the schema and the brand directory but scopes batching to one HTTP request.
func (c *catalog) graphQL() http.Handler {
	schema := c.cardSchema()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			// Query contains the GraphQL document.
			Query string
			// Variables supplies values for document arguments.
			Variables map[string]any
			// OperationName selects an operation in a multi-operation document.
			OperationName string
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&input); err != nil {
			http.Error(w, "invalid GraphQL request", http.StatusBadRequest)
			return
		}
		var batches, keys atomic.Int64
		batcher, err := soroi.NewBatcher(
			r.Context(),
			func(ctx context.Context, ids []string) (map[string]soroi.BatchResult[string], error) {
				batches.Add(1)
				keys.Add(int64(len(ids)))
				return c.brandBatch(ctx, ids)
			},
			soroi.BatchOptions{MaxBatchSize: 64},
		)
		if err != nil {
			http.Error(w, "brand loader unavailable", http.StatusServiceUnavailable)
			return
		}
		defer batcher.Close()
		result := graphql.Do(graphql.Params{
			Context:        r.Context(),
			Schema:         schema,
			RequestString:  input.Query,
			VariableValues: input.Variables,
			OperationName:  input.OperationName,
			RootObject:     map[string]any{"loader": &brandLoader{batcher: batcher, ids: []string{}}},
		})
		result.Extensions = map[string]any{"batches": batches.Load(), "keys": keys.Load()}
		writeJSON(w, result)
	})
}

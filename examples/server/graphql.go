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

// stockBatch models one bulk inventory lookup with one outcome per distinct SKU.
func (s *sale) stockBatch(ctx context.Context, skus []string) (map[string]soroi.BatchResult[int], error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.reads.Add(1)
	rows := make(map[string]soroi.BatchResult[int], len(skus))
	for _, sku := range skus {
		p := s.products[sku]
		if p == nil {
			rows[sku] = soroi.BatchResult[int]{Err: errors.New("unknown product")}
			continue
		}
		left, err := readStock(ctx, p)
		if err != nil {
			return nil, err
		}
		rows[sku] = soroi.BatchResult[int]{Data: left}
	}
	return rows, nil
}

// stockLoader collects the stock fields selected in one GraphQL operation.
type stockLoader struct {
	// batcher deduplicates SKUs and matches bulk results to their original positions.
	batcher *soroi.Batcher[string, int]
	// skus contains one entry for every stock resolver, including duplicates.
	skus []string
	// results holds the ordered outcomes shared by deferred field resolvers.
	results []soroi.BatchResult[int]
}

// resolveStock registers a field now and returns its value after graphql-go visits all siblings.
func resolveStock(p graphql.ResolveParams) (any, error) {
	loader := p.Info.RootValue.(map[string]any)["loader"].(*stockLoader)
	index := len(loader.skus)
	loader.skus = append(loader.skus, p.Source.(string))
	// graphql-go evaluates these functions serially after collecting sibling fields.
	// The first one dispatches the entire list without a timer or a goroutine per field.
	return func() (any, error) {
		if loader.results == nil {
			loader.results = loader.batcher.LoadMany(p.Context, loader.skus)
		}
		result := loader.results[index]
		return result.Data, result.Err
	}, nil
}

// boardSchema keeps inventory access lazy so selecting only sku costs no stock reads.
func boardSchema() graphql.Schema {
	board := graphql.NewObject(graphql.ObjectConfig{
		Name: "Board",
		Fields: graphql.Fields{
			"sku": {
				Type:    graphql.NewNonNull(graphql.String),
				Resolve: func(p graphql.ResolveParams) (any, error) { return p.Source, nil },
			},
			"stock": {Type: graphql.Int, Resolve: resolveStock},
		},
	})
	query := graphql.NewObject(graphql.ObjectConfig{
		Name: "Query",
		Fields: graphql.Fields{
			"boards": {
				Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(board))),
				Args: graphql.FieldConfigArgument{
					"skus": {Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(graphql.String)))},
				},
				Resolve: func(p graphql.ResolveParams) (any, error) { return p.Args["skus"], nil },
			},
		},
	})
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: query})
	if err != nil {
		panic(err)
	}
	return schema
}

// graphQL shares the schema and the sale's read budget but scopes batching to one HTTP request.
func (s *sale) graphQL() http.Handler {
	schema := boardSchema()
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
			func(ctx context.Context, skus []string) (map[string]soroi.BatchResult[int], error) {
				batches.Add(1)
				keys.Add(int64(len(skus)))
				return s.stockBatch(ctx, skus)
			},
			soroi.BatchOptions{MaxBatchSize: 64, Executor: s.budget},
		)
		if err != nil {
			http.Error(w, "stock loader unavailable", http.StatusServiceUnavailable)
			return
		}
		defer batcher.Close()
		result := graphql.Do(graphql.Params{
			Context:        r.Context(),
			Schema:         schema,
			RequestString:  input.Query,
			VariableValues: input.Variables,
			OperationName:  input.OperationName,
			RootObject:     map[string]any{"loader": &stockLoader{batcher: batcher, skus: []string{}}},
		})
		result.Extensions = map[string]any{"batches": batches.Load(), "keys": keys.Load()}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	})
}

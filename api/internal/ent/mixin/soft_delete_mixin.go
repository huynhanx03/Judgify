package mixin

import (
	"context"
	"fmt"

	"entgo.io/ent"
	"entgo.io/ent/dialect/sql"

	commonent "github.com/huynhanx03/go-common/pkg/database/ent"

	gen "github.com/huynhanx03/judgify/internal/ent/generate"
	generatedintercept "github.com/huynhanx03/judgify/internal/ent/generate/intercept"
)

// SoftDeleteMixin embeds shared soft-delete behavior and connects the hook to
// this service's generated Ent client.
type SoftDeleteMixin struct {
	commonent.SoftDeleteMixin
}

// Interceptors adapts Ent's generated query before adding the shared
// soft-delete predicate to its SQL selector.
func (SoftDeleteMixin) Interceptors() []ent.Interceptor {
	return []ent.Interceptor{
		ent.TraverseFunc(func(ctx context.Context, query ent.Query) error {
			generatedQuery, ok := query.(gen.Query)
			if !ok {
				return fmt.Errorf("unexpected Ent query %T", query)
			}
			adapted, err := generatedintercept.NewQuery(generatedQuery)
			if err != nil {
				return err
			}
			adapted.WhereP(sql.FieldIsNull(commonent.SoftDeleteAtColumnName))
			return nil
		}),
	}
}

// Hooks converts delete operations into soft-delete updates.
func (d SoftDeleteMixin) Hooks() []ent.Hook {
	return []ent.Hook{
		commonent.SoftDeleteHook(func(ctx context.Context, m ent.Mutation) (ent.Value, error) {
			mx, ok := m.(interface{ Client() *gen.Client })
			if !ok {
				return nil, fmt.Errorf("unexpected mutation type %T", m)
			}
			return mx.Client().Mutate(ctx, m)
		}),
	}
}

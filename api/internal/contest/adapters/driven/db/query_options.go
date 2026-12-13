package db

import (
	"strings"

	commondto "github.com/huynhanx03/go-common/pkg/dto"
	"github.com/huynhanx03/go-common/pkg/utils"

	entity "github.com/huynhanx03/judgify/internal/contest/domain"
	"github.com/huynhanx03/judgify/internal/ent/generate/contest"
	"github.com/huynhanx03/judgify/internal/ent/generate/predicate"
)

func contestSearchPredicates(opts *commondto.QueryOptions) []predicate.Contest {
	if opts == nil {
		return nil
	}
	result := make([]predicate.Contest, 0, len(opts.Filters))
	for _, filter := range opts.Filters {
		key := utils.ToSnakeCase(filter.Key)
		if key == "status" {
			state, ok := filter.Value.(string)
			if !ok {
				continue
			}
			statusID := contestStateID(entity.ContestState(strings.TrimSpace(state)))
			result = append(result, contest.StatusIDEQ(statusID))
			continue
		}
		if key != "name" {
			continue
		}
		term, ok := filter.Value.(string)
		if !ok {
			continue
		}
		term = strings.TrimSpace(term)
		if term != "" {
			result = append(result, contest.TitleContainsFold(term))
		}
	}
	return result
}

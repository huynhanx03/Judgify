package http

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestSearchQueryParsesTagAndDifficultyFilters(t *testing.T) {
	difficultyID := uuid.New()
	tagID := uuid.New()
	difficulty := difficultyID.String()

	actual, err := searchQuery(&materialSearchRequest{
		DifficultyID: &difficulty, TagIDs: []string{tagID.String()},
		Text: "graphs", Limit: 10,
	})

	require.NoError(t, err)
	require.Equal(t, "graphs", actual.Text)
	require.Equal(t, &difficultyID, actual.DifficultyID)
	require.Equal(t, []uuid.UUID{tagID}, actual.TagIDs)
	require.Equal(t, 10, actual.Limit)
}

package http

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestToUpdateRankCommandParsesHTTPID(t *testing.T) {
	id := uuid.New()
	minRating := 1200

	actualID, command, err := toUpdateRankCommand(&updateRankRequest{ID: id.String(), MinRating: &minRating})

	require.NoError(t, err)
	require.Equal(t, id, actualID)
	require.Equal(t, &minRating, command.MinRating)
}

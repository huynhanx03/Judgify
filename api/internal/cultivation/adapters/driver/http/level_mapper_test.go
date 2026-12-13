package http

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestToUpdateLevelCommandParsesHTTPID(t *testing.T) {
	id := uuid.New()
	minExp := int64(120)

	actualID, command, err := toUpdateLevelCommand(&updateLevelRequest{ID: id.String(), MinExp: &minExp})

	require.NoError(t, err)
	require.Equal(t, id, actualID)
	require.Equal(t, &minExp, command.MinExp)
}

package http

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestToUpdateElementCommandParsesHTTPID(t *testing.T) {
	id := uuid.New()
	code := "fire"

	actualID, command, err := toUpdateElementCommand(&updateElementRequest{ID: id.String(), Code: &code})

	require.NoError(t, err)
	require.Equal(t, id, actualID)
	require.Equal(t, &code, command.Code)
}

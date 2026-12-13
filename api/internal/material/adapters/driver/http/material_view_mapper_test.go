package http

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestParseMaterialID(t *testing.T) {
	id := uuid.New()
	actual, err := parseID(id.String())

	require.NoError(t, err)
	require.Equal(t, id, actual)
}

func TestParseMaterialIDRejectsInvalidUUID(t *testing.T) {
	_, err := parseID("invalid")
	require.Error(t, err)
}

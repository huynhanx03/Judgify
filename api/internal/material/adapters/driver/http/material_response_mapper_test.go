package http

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	contract "github.com/huynhanx03/judgify/internal/material/contract"
	problemContract "github.com/huynhanx03/judgify/internal/problem/contract"
)

func TestMapMaterialFormatsNestedUUIDs(t *testing.T) {
	materialID := uuid.New()
	authorID := uuid.New()
	difficultyID := uuid.New()
	tagID := uuid.New()

	response := mapMaterial(&contract.MaterialResponse{
		ID: materialID, AuthorID: authorID, Title: "Graph basics",
		Difficulty: &problemContract.DifficultyResult{ID: difficultyID, Name: "Easy"},
		Tags:       []*problemContract.TagResult{{ID: tagID, Name: "graphs"}},
	})

	require.Equal(t, materialID.String(), response.ID)
	require.Equal(t, authorID.String(), response.AuthorID)
	require.Equal(t, difficultyID.String(), response.Difficulty.ID)
	require.Equal(t, tagID.String(), response.Tags[0].ID)
}

func TestResponsePageMapsRecordsAndCursor(t *testing.T) {
	id := uuid.New()

	response := responsePage([]*contract.MaterialResponse{{ID: id, Title: "Graph basics"}}, "next")

	require.Equal(t, id.String(), response.Records[0].ID)
	require.Equal(t, "next", response.NextCursor)
}

func TestMapMaterialVersionFormatsUUIDs(t *testing.T) {
	versionID := uuid.New()
	materialID := uuid.New()
	tagID := uuid.New()

	response := mapMaterialVersion(&contract.MaterialVersionResponse{
		ID: versionID, MaterialID: materialID, TagIDs: []uuid.UUID{tagID},
	})

	require.Equal(t, versionID.String(), response.ID)
	require.Equal(t, materialID.String(), response.MaterialID)
	require.Equal(t, []string{tagID.String()}, response.TagIDs)
}

func TestMapReceiptFormatsUUIDs(t *testing.T) {
	materialID := uuid.New()
	commandID := uuid.New()
	eventID := uuid.New()

	response := mapReceipt(&contract.MaterialMutationReceipt{
		MaterialID: materialID, CommandID: commandID, EventID: eventID,
	})

	require.Equal(t, materialID.String(), response.MaterialID)
	require.Equal(t, commandID.String(), response.CommandID)
	require.Equal(t, eventID.String(), response.EventID)
}

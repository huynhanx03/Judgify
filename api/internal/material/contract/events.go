package contract

import "github.com/google/uuid"

const (
	AggregateMaterial = "material"
	EventCreatedV1    = "material.created.v1"
	EventSavedV1      = "material.saved.v1"
	EventArchivedV1   = "material.archived.v1"
	EventRestoredV1   = "material.restored.v1"
	EventRolledBackV1 = "material.rolled_back.v1"
)

// ChangedV1 is a bounded invalidation fact emitted with each committed write.
type ChangedV1 struct {
	MaterialID uuid.UUID      `json:"material_id"`
	Version    int64          `json:"version"`
	Status     MaterialStatus `json:"status"`
}

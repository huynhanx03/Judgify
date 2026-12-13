package db

import (
	"github.com/google/uuid"

	entity "github.com/huynhanx03/judgify/internal/cultivation/domain"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/ent/generate/trait"
)

// BuildCreateTrait builds the create mutation for Trait.
func BuildCreateTrait(client *generate.Client, e *entity.Trait) *generate.TraitCreate {
	b := client.Trait.Create().
		SetCode(e.Code).
		SetType(trait.Type(e.Type)).
		SetName(e.Name).
		SetRarityID(e.RarityID).
		SetDisplayOrder(e.DisplayOrder).
		SetActive(e.Active)
	if e.Description != "" {
		b.SetDescription(e.Description)
	}
	if e.ID != uuid.Nil {
		b.SetID(e.ID)
	}
	return b
}

// BuildUpdateTrait builds the update mutation for Trait.
func BuildUpdateTrait(client *generate.Client, e *entity.Trait) *generate.TraitUpdateOne {
	b := client.Trait.UpdateOneID(e.ID).
		SetType(trait.Type(e.Type)).
		SetRarityID(e.RarityID).
		SetDisplayOrder(e.DisplayOrder).
		SetActive(e.Active)
	return b
}

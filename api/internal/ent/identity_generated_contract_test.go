package ent

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/huynhanx03/judgify/internal/ent/generate/attributedefinition"
	"github.com/huynhanx03/judgify/internal/ent/generate/authchallenge"
	"github.com/huynhanx03/judgify/internal/ent/generate/outboxevent"
	"github.com/huynhanx03/judgify/internal/ent/generate/userattributevalue"
	"github.com/huynhanx03/judgify/internal/ent/generate/userrecoverycontact"
)

func TestGeneratedSecurityEnumsKeepPurposesClosed(t *testing.T) {
	t.Parallel()

	require.NoError(t, authchallenge.PurposeValidator(authchallenge.PurposeMfaLogin))
	require.NoError(t, authchallenge.PurposeValidator(authchallenge.PurposePasswordReset))
	require.NoError(t, authchallenge.PurposeValidator(authchallenge.PurposeRecoveryContactVerification))
	require.Error(t, authchallenge.PurposeValidator(authchallenge.Purpose("invitation")))
	require.NoError(t, outboxevent.StateValidator(outboxevent.StateCancelled))
	require.NoError(t, userrecoverycontact.PurposeValidator(userrecoverycontact.PurposeRegistration))
	require.NoError(t, userrecoverycontact.PurposeValidator(userrecoverycontact.PurposeReplacement))
	require.Error(t, userrecoverycontact.PurposeValidator(userrecoverycontact.Purpose("invitation")))
}

func TestGeneratedProfileSchemaUsesFlatDefinitionsAndValues(t *testing.T) {
	t.Parallel()

	for _, definitionColumn := range []string{
		"id",
		"data_type",
		"label",
		"description",
		"visibility",
		"validation",
		"version",
		"required",
	} {
		require.Contains(t, attributedefinition.Columns, definitionColumn)
	}
	require.NotContains(t, attributedefinition.Columns, "key")
	for _, removedColumn := range []string{
		"tenant_id",
		"definition_revision_id",
		"source_revision_id",
		"source_value_version",
	} {
		require.NotContains(t, userattributevalue.Columns, removedColumn)
	}
	for _, valueColumn := range []string{
		"user_id",
		"attribute_id",
		"value",
		"version",
	} {
		require.Contains(t, userattributevalue.Columns, valueColumn)
	}
}

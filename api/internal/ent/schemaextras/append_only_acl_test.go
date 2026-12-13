package schemaextras

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestJudgifyAppendOnlyACLDDLIsDeterministicAndComplete(t *testing.T) {
	t.Parallel()

	first, err := JudgifyAppendOnlyACLDDL("public")
	require.NoError(t, err)
	second, err := JudgifyAppendOnlyACLDDL("public")
	require.NoError(t, err)
	require.Equal(t, first, second)

	for _, role := range []string{judgifyAPIRole, judgifyWorkerRole} {
		require.Contains(t, first, "FROM pg_roles WHERE rolname = '"+role+"'")
		for _, table := range AppendOnlyTables() {
			statement := "REVOKE UPDATE, DELETE, TRUNCATE ON TABLE \"public\".\"" + table + "\" FROM " + role + ";"
			require.Equal(t, 1, strings.Count(first, statement), statement)
		}
	}
}

func TestJudgifyAppendOnlyACLDDLRejectsInvalidSchema(t *testing.T) {
	t.Parallel()

	_, err := JudgifyAppendOnlyACLDDL("public; DROP SCHEMA public")
	require.Error(t, err)
}

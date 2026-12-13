package schema

import "entgo.io/ent/dialect"

func postgresJSONBType() map[string]string {
	return map[string]string{dialect.Postgres: "jsonb"}
}

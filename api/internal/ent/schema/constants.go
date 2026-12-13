package schema

const (
	problemNilUUIDSQL    = "'00000000-0000-0000-0000-000000000000'::uuid"
	problemZeroDigestSQL = "decode(repeat('00', 32), 'hex')"
)

package schemaextras

import (
	"fmt"
	"strings"
)

// JudgifyOutboxPayloadDDL permits erasing only security-email payloads after
// the outbox event reaches a terminal state.
func JudgifyOutboxPayloadDDL(schema string) (string, error) {
	if schema != "" && !postgresIdentifierPattern.MatchString(schema) {
		return "", fmt.Errorf("schema extras: invalid PostgreSQL schema identifier %q", schema)
	}
	table := qualify(schema, "outbox_events")
	function := qualify(schema, "outbox_event_payload_write_guard")
	var ddl strings.Builder
	fmt.Fprintf(&ddl, `CREATE FUNCTION %s() RETURNS trigger
LANGUAGE plpgsql AS $outbox_payload_guard$
BEGIN
  IF NEW.payload_expires_at IS DISTINCT FROM OLD.payload_expires_at THEN
    RAISE EXCEPTION 'outbox payload expiry is immutable';
  END IF;

  IF NEW.payload IS NOT DISTINCT FROM OLD.payload AND
     NEW.payload_erased_at IS NOT DISTINCT FROM OLD.payload_erased_at THEN
    RETURN NEW;
  END IF;

  IF OLD.event_type NOT IN (
       'identity.security_email.password_reset.v1',
       'identity.security_email.recovery_contact_verification.v1'
     ) OR OLD.payload IS NULL OR NEW.payload IS NOT NULL OR
     OLD.payload_erased_at IS NOT NULL OR NEW.payload_erased_at IS NULL OR
     OLD.state NOT IN ('pending', 'leased') OR
     NEW.state NOT IN ('published', 'dead', 'cancelled') OR
     NEW.event_type IS DISTINCT FROM OLD.event_type THEN
    RAISE EXCEPTION 'outbox payload may only be erased on a terminal security-email transition';
  END IF;

  RETURN NEW;
END;
$outbox_payload_guard$;

CREATE TRIGGER outbox_event_payload_write_guard
BEFORE UPDATE OF payload, payload_expires_at, payload_erased_at ON %s
FOR EACH ROW EXECUTE FUNCTION %s();`, function, table, function)
	return ddl.String(), nil
}

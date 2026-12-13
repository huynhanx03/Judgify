package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
)

func TestAtlasSchemaIncludesCommandReceiptIdentityIndexes(t *testing.T) {
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(workingDirectory); err != nil {
			t.Errorf("restore working directory: %v", err)
		}
	})

	var ddl bytes.Buffer
	if err := writeAtlasSchema(context.Background(), &ddl); err != nil {
		t.Fatalf("write desired schema: %v", err)
	}

	for _, index := range []string{
		"command_receipts_refresh_replacement_id_key",
		"command_receipts_issuance_session_id_key",
		"command_receipts_issuance_refresh_token_id_key",
		"command_receipts_issuance_trait_offer_id_key",
	} {
		if !strings.Contains(ddl.String(), index) {
			t.Errorf("Atlas desired schema is missing command receipt identity index %q", index)
		}
	}
}

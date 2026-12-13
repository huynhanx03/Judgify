package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
)

func TestInventoryCommandDefaultsToCheckedInMigrations(t *testing.T) {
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

	var output, stderr bytes.Buffer
	code := inventoryCommand(context.Background(), []string{"--format", "markdown"}, nil, &output, &stderr)
	if code != 0 {
		t.Fatalf("inventory command returned %d: %s", code, stderr.String())
	}
	if !strings.Contains(output.String(), "20261206000000_schema_closeout.sql") {
		t.Fatalf("inventory omitted the consolidated schema migration:\n%s", output.String())
	}
}

#!/usr/bin/env sh
set -eu

go mod edit -dropreplace=github.com/huynhanx03/go-common
go mod download
go mod verify

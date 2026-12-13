#!/usr/bin/env bash
set -euo pipefail

api_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$api_root"

ports_package="github.com/huynhanx03/judgify/internal/ports"
mocks_dir="internal/testutil/mocks"

for domain in identity problem contest submission cultivation; do
	file="$mocks_dir/$domain.go"
	interfaces="$(sed -n "s|^//[[:space:]]*mockgen .*${ports_package} ||p" "$file")"
	if [[ -z "$interfaces" ]]; then
		echo "mock generation: missing interface list in $file" >&2
		exit 2
	fi
	interfaces="${interfaces//,/ }"
	read -r -a names <<<"$interfaces"
	interface_list="$(IFS=,; printf '%s' "${names[*]}")"
	go run go.uber.org/mock/mockgen \
		-destination="$file" \
		-package=mocks \
		"$ports_package" "$interface_list"
done

go run go.uber.org/mock/mockgen \
	-source=internal/ports/material.go \
	-destination="$mocks_dir/material.go" \
	-package=mocks

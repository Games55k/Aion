//go:build e2e

// Real-window smoke check entry point (dev-only; never enabled in default/release builds or CI gates).
// Build and run in an isolated temp directory:
//
//	dir=$(mktemp -d /tmp/aion-e2e.XXXXXX)
//	go build -tags e2e -o "$dir/Aion" .
//	MYGO_AUTOMATION="$dir/app.sock" "$dir/Aion" -data-dir "$dir/data"
//	mygo-automation open --socket "$dir/app.sock" && mygo-automation snapshot -i
package main

import _ "github.com/egoist/mygo/plugins/automation"

# Live end-to-end tests

These tests exercise a running panel and agent against the real node runtime. They are
guarded by the `e2e` build tag so normal `go test ./...` runs do not require a live host.

```sh
DELPHI_E2E_BASE=https://127.0.0.1:8080 \
DELPHI_E2E_TOKEN="$ADMIN_TOKEN" \
DELPHI_E2E_INSECURE=1 \
DELPHI_E2E_STOP_RUNNING=1 \
DELPHI_E2E_OWNER=your-minecraft-name \
go test -tags e2e -timeout 20m -v ./e2e
```

`DELPHI_E2E_STOP_RUNNING=1` temporarily stops any already-running servers so the test can
boot its source and clone without exceeding node memory. Those servers are restarted during
cleanup even when the test fails. The test creates and deletes its own source and clone.

`DELPHI_E2E_TEMPLATE` defaults to `builtin-dev`. The tests verify server creation, clone
creation with a fresh world, untouched-clone promotion equivalence, plugin installation,
file changes, promotion, a production restart, and the promoted plugin/file state. A second
scenario covers custom clone ports, plugin inheritance from the source, clone deletion, and
recreating a clone after the first one is deleted.

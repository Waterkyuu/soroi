# PR Mission Control

Run a Model Context Protocol server and client in memory with Go 1.25 or later. From the repository root, run the following commands. No credentials, model or external CI service are required.

```sh
cd examples/mcp
go run .
go test -race ./...
```

- [Server](server.go) shares a typed CI report across 40 calls to `get_pr_checks` and `get_failed_jobs`. Only the first call reads the simulated CI source.
- [Client](client.go) gives 100 local watchers separate query handles. Together they issue one initial `resources/read` for PR #42.
- [Replay](main.go) changes the source from `FAILED` to `PASSED`, invalidates the server cache and sends an MCP notification. One more read updates all 100 watchers. The watcher for PR #43 receives no update.

The [tests](main_test.go) verify the transcript and error cases. See the [English guide](../../docs/mcp.en-US.md) or [Chinese guide](../../docs/mcp.zh-CN.md) for the query keys, notification flow and limitations.

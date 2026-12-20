# Integration recipe: Board (accepts a call)

Board shows items that other plugins in the same vault provide. It is one
half of a pair; [integrate-feed](../integrate-feed) is the other.

**Manifest.** Board accepts one call. Its namespace comes from the
repository owner and its id, `example/recipe-board`, so the full call name
is `example/recipe-board/v1/items`.

```yaml
integrations:
  accepts:
    - v1/items
```

**Daemon** (`reciped/main.go`). Because Board accepts a call, the vault
gives its daemon `CV_INTEGRATION_SOCKET`. When the tab asks for `items`,
the daemon writes one JSON line to list providers, then one per provider:

```json
{"id":1,"call":"providers","for":"v1/items"}
{"id":1,"to":"recipe-feed","call":"v1/items","params":{}}
```

Each answer is one line with `result` or `error`. A provider that fails
becomes an error row; it does not break the list.

**plugin.wasm** (`wasm/main.go`) only asks its own daemon. With no provider
in the vault it says so and suggests adding Feed.

**Test.** `tests/integrate_test.go` installs Board, then Feed, in one vault
through the real engine, agent and supervisor, and checks the items, the
`integration.call` audit entry, and the empty state.

See [Integrations](https://dlebee.github.io/credential-vault-docs/write-plugin/integrations)
in the docs for the whole protocol.

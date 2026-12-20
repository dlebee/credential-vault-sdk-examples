# Integration recipe: Feed (provides a call)

Feed answers Board's `v1/items`. It is one half of a pair;
[integrate-board](../integrate-board) is the other.

**Manifest.** The key is the plugin Feed answers for; `name` is that
plugin's namespace. A provider runs exactly one daemon.

```yaml
integrations:
  provides:
    recipe-board:
      name: example/recipe-board
      calls:
        - v1/items
```

**Daemon** (`reciped/main.go`). The vault's supervisor sends Board's call
to Feed's control socket as an ordinary JSON-RPC request, with the full
call name as the method:

```json
{"jsonrpc":"2.0","id":"cv-int-1","method":"example/recipe-board/v1/items","params":{}}
```

Feed answers like any other request: `{"items":[...]}`.

**The rule that keeps answers in the vault.** Methods with a `/` in their
name come only through the supervisor's relay. The tab's **Peek** button
has Feed's own plugin.wasm try the method anyway; the vault refuses it with
"integration calls come only from plugins in this vault". Real providers
hand out tokens and kubeconfigs this way, and this rule is why those never
reach a plugin's UI.

See [Integrations](https://dlebee.github.io/credential-vault-docs/write-plugin/integrations)
in the docs for the whole protocol.

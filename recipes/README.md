# Recipes

Short Go plugins. Each folder is a complete plugin: `cvplugin.yaml`,
`plugin.wasm` source, daemon `reciped`, Makefile, and README.

| Folder | Host feature |
|---|---|
| [ask-host](ask-host) | dynamic network rule with `askHost` |
| [tcp-tls](tcp-tls) | TCP channel with TLS client certificates |
| [unix](unix) | unix channel |
| [tabs](tabs) | tabs in the component set |
| [table](table) | table with select many and a `needs:` button |
| [store](store) | `store` for small plugin state |
| [add-tool](add-tool) | `addTool` for an optional tool |
| [integrate-board](integrate-board) + [integrate-feed](integrate-feed) | an integration: Board accepts `v1/items`, Feed provides it |

Build one recipe with `make` in that folder. The repository root `make`
builds all of them.

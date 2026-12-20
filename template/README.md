# New plugin from a starter

```
./template/new-plugin.sh --from go --id my-plugin --name "My Plugin" \
    --repo github.com/example/my-plugin --out ../my-plugin
```

`--from` is `go`, `rust`, or `typescript`. The script copies that starter
without `dist/`, then rewrites the plugin id, display name, repository,
and Go module path. A TypeScript copy includes `tools-fetch.sh` and
writes downloads into its own gitignored `tools/` folder. Run `make` in
the new folder.

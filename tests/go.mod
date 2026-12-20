module github.com/example/credential-vault-sdk-examples/tests

go 1.26.0

require github.com/dlebee/credential-vault v0.0.0

require (
	github.com/tetratelabs/wazero v1.9.0 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)

// REWRITE checkout. From tests/ the default ../credential-vault-rewrite
// is ../../credential-vault-rewrite.
replace github.com/dlebee/credential-vault => ../../credential-vault-rewrite

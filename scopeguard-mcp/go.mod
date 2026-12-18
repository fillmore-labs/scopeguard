module fillmore-labs.com/scopeguard/scopeguard-mcp

go 1.26.0

require (
	fillmore-labs.com/scopeguard v0.0.9
	github.com/google/go-cmp v0.7.0
	github.com/google/jsonschema-go v0.4.4
	github.com/modelcontextprotocol/go-sdk v1.9.1-0.20261214170414-60f099d3b548
	go.yaml.in/yaml/v3 v3.0.6
	golang.org/x/tools v0.54.0
)

require (
	github.com/segmentio/asm v1.2.1 // indirect
	github.com/segmentio/encoding v0.5.4 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/oauth2 v0.38.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/time v0.16.0 // indirect
)

tool fillmore-labs.com/scopeguard/internal/cmd/bitmask

replace fillmore-labs.com/scopeguard => ..

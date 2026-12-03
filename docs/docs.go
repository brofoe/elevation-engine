// Package docs holds the documents the app serves, embedded so the binary
// works offline: the assumptions and the code rules modelled (ADR-0030),
// whose rules section `go test ./compliance -update` regenerates.
package docs

import _ "embed"

// Assumptions is ASSUMPTIONS.md, the customer's document of assumptions
// and the code rules modelled (R4).
//
//go:embed ASSUMPTIONS.md
var Assumptions string

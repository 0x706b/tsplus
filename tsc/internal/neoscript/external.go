package neoscript

import "github.com/0x706b/neoscript/tsc/internal/core"

type ExternalTag struct {
	Payload string
	Span    core.TextRange
}

type ExternalDefinition struct {
	Name string
	Kind string
	Tags []ExternalTag
}

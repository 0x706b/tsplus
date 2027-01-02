package contentmappertest

import (
	"context"
	"fmt"

	"github.com/0x706b/neoscript/tsc/internal/contentmapper"
	"github.com/0x706b/neoscript/tsc/internal/json"
)

type supplementalHandler struct{ noNotifications }

func (supplementalHandler) HandleRequest(ctx context.Context, method string, params json.Value) (any, error) {
	switch method {
	case contentmapper.MethodInitialize:
		return initializeResult("mapper"), nil
	case contentmapper.MethodTransform:
		var p contentmapper.TransformParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		mappedOutput, err := identityMappedOutput(p.Content)
		if err != nil {
			return nil, err
		}
		return contentmapper.TransformResult{
			Text: "export {};", Extension: ".ts",
			Supplemental: []contentmapper.SupplementalOutput{{MappedOutput: mappedOutput}},
		}, nil
	default:
		return nil, fmt.Errorf("contentmappertest: unexpected method %q", method)
	}
}

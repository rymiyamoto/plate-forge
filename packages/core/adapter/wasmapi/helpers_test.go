package wasmapi_test

import (
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/wasmapi"
	"github.com/rymiyamoto/plate-forge/packages/core/usecase/generate"
)

func core(t *testing.T, data []byte) *wasmapi.Core {
	t.Helper()
	c := new(wasmapi.Core)
	if err := c.SetFont(data); err != nil {
		t.Fatal(err)
	}
	return c
}

func partNames(res generate.Result) []string {
	names := make([]string, len(res.Parts))
	for i, p := range res.Parts {
		names[i] = p.Name
	}
	return names
}

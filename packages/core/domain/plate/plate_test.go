package plate_test

import (
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/plate"
)

// smoke がこの名前を確かめ、画面にも渡すので固定する
func TestPartBase(t *testing.T) {
	t.Parallel()
	if got, want := plate.PartBase, "base"; got != want {
		t.Errorf("PartBase = %q, want %q", got, want)
	}
}

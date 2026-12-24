package plate_test

import (
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/plate"
)

// smoke がこの名前を確かめ、画面にも渡すので固定する
func TestPartNames(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		got  string
		want string
	}{
		{name: "PartBase", got: plate.PartBase, want: "base"},
		{name: "PartLogo", got: plate.PartLogo, want: "logo"},
		{name: "PartText", got: plate.PartText, want: "text"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.got != tt.want {
				t.Errorf("%s = %q, want %q", tt.name, tt.got, tt.want)
			}
		})
	}
}

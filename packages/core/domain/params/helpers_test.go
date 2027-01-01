package params_test

import (
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
)

type validateCase struct {
	name     string
	mod      func(*params.Params)
	wantErr  bool
	wantWarn []string
}

func checkValidate(t *testing.T, tests []validateCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := params.Default()
			tt.mod(&p)
			warns, err := p.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("%+v.Validate() error = %v, wantErr %v", p, err, tt.wantErr)
			}
			if !slices.Equal(warns, tt.wantWarn) {
				t.Errorf("%+v.Validate() warnings = %v, want %v", p, warns, tt.wantWarn)
			}
		})
	}
}

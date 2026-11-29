package repository

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTotalSkipsCountForPartialPages(t *testing.T) {
	cases := []struct {
		name             string
		limit, offset, n int
		want             int64
		wantCount        bool
	}{
		{"empty first page", 10, 0, 0, 0, false},
		{"partial first page", 10, 0, 3, 3, false},
		{"full first page", 10, 0, 10, 99, true},
		{"partial later page", 10, 20, 4, 24, false},
		{"full later page", 10, 20, 10, 99, true},
		{"empty page beyond the end", 10, 500, 0, 99, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			counted := false
			got, err := total(tc.limit, tc.offset, tc.n, func() (int64, error) { counted = true; return 99, nil })
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.wantCount, counted)
		})
	}
}

package cluster

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLabelSelectorMatches(t *testing.T) {
	labels := map[string]string{"env": "ci", "team": "mco"}

	for _, tc := range []struct {
		selector string
		want     bool
	}{
		{"", true},
		{"env=ci", true},
		{"env==ci", true},
		{"env=prod", false},
		{"env", true},
		{"nope", false},
		{"env=ci,team=mco", true},
		{"env=ci, nope", false},
	} {
		s, err := ParseLabelSelector(tc.selector)
		require.NoError(t, err, tc.selector)
		assert.Equal(t, tc.want, s.Matches(labels), tc.selector)
	}

	// The zero value, without parsing, matches too.
	assert.True(t, LabelSelector{}.Matches(labels))
}

func TestParseLabelSelectorRejects(t *testing.T) {
	for _, selector := range []string{"env=ci,,team", "=ci"} {
		_, err := ParseLabelSelector(selector)
		assert.Error(t, err, selector)
	}
}

package cluster

import (
	"fmt"
	"strings"
)

// LabelSelector is the parsed form of a cluster listing selector. A
// term is key=value, key==value, or a bare key meaning presence;
// comma-separated terms must all match. The zero value matches
// everything.
type LabelSelector struct {
	terms []labelTerm
}

type labelTerm struct {
	key   string
	value string
	// bare is true for a presence term.
	bare bool
}

// ParseLabelSelector parses the wire grammar of ListClusters requests.
func ParseLabelSelector(selector string) (LabelSelector, error) {
	if selector == "" {
		return LabelSelector{}, nil
	}
	var s LabelSelector
	for _, raw := range strings.Split(selector, ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return LabelSelector{}, fmt.Errorf("invalid label selector %q: empty term", selector)
		}
		term := labelTerm{key: raw, bare: true}
		if key, value, ok := strings.Cut(raw, "="); ok {
			// key==value is the kubectl synonym for key=value: the
			// second "=" ends up at the front of the value.
			term = labelTerm{key: key, value: strings.TrimPrefix(value, "=")}
		}
		if term.key == "" {
			return LabelSelector{}, fmt.Errorf("invalid label selector %q: empty key in %q", selector, raw)
		}
		s.terms = append(s.terms, term)
	}
	return s, nil
}

// Matches reports whether labels satisfy every term.
func (s LabelSelector) Matches(labels map[string]string) bool {
	for _, term := range s.terms {
		value, ok := labels[term.key]
		if !ok {
			return false
		}
		if !term.bare && value != term.value {
			return false
		}
	}
	return true
}

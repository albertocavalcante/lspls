// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/albertocavalcante/lspls/model"
)

// typeFilter splits the value of -t and checks each name against the types of
// the spec, so that a typo is an error and not an empty file.
func typeFilter(value string, m *model.Model, includeProposed bool) ([]string, error) {
	if value == "" {
		return nil, nil
	}

	proposed := make(map[string]bool)
	for _, s := range m.Structures {
		proposed[s.Name] = s.Proposed
	}
	for _, e := range m.Enumerations {
		proposed[e.Name] = e.Proposed
	}
	for _, a := range m.TypeAliases {
		proposed[a.Name] = a.Proposed
	}

	var names []string
	var errs []error
	for name := range strings.SplitSeq(value, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		isProposed, known := proposed[name]
		switch {
		case !known:
			if closest := closestName(name, proposed, includeProposed); closest != "" {
				errs = append(errs, fmt.Errorf("unknown type %q (did you mean %q?)", name, closest))
			} else {
				errs = append(errs, fmt.Errorf("unknown type %q", name))
			}
		case isProposed && !includeProposed:
			errs = append(errs, fmt.Errorf("type %q is proposed, use --proposed to include it", name))
		default:
			names = append(names, name)
		}
	}
	if len(errs) == 0 && len(names) == 0 {
		errs = append(errs, fmt.Errorf("no type names in %q", value))
	}
	return names, errors.Join(errs...)
}

// closestName returns the type name that needs the fewest edits to become name,
// ignoring case, or "" when none is close.
func closestName(name string, proposed map[string]bool, includeProposed bool) string {
	candidates := make([]string, 0, len(proposed))
	for candidate, isProposed := range proposed {
		if includeProposed || !isProposed {
			candidates = append(candidates, candidate)
		}
	}
	slices.Sort(candidates)

	// A third of the letters may be wrong, and always at least one.
	best, bestDistance := "", max(1, len(name)/3)+1
	for _, candidate := range candidates {
		if d := editDistance(strings.ToLower(name), strings.ToLower(candidate)); d < bestDistance {
			best, bestDistance = candidate, d
		}
	}
	return best
}

// editDistance is the Levenshtein distance between a and b.
func editDistance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		diagonal := row[0]
		row[0] = i
		for j := 1; j <= len(b); j++ {
			substitution := diagonal
			if a[i-1] != b[j-1] {
				substitution++
			}
			diagonal = row[j]
			row[j] = min(substitution, row[j]+1, row[j-1]+1)
		}
	}
	return row[len(b)]
}

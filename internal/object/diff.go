// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package object

import "sort"

// Diff returns the sorted paths at which a and b differ. A list whose length or
// membership differs is reported as the list itself. Ignore rules do not apply.
func Diff(a, b any, r Rules) []string {
	found := map[string]bool{}
	diff(a, b, "", r, found)
	if len(found) == 0 {
		return nil
	}
	out := make([]string, 0, len(found))
	for p := range found {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func diff(a, b any, path string, r Rules, found map[string]bool) {
	if am, ok := a.(map[string]any); ok {
		if bm, ok := b.(map[string]any); ok {
			for k, av := range am {
				if bv, ok := bm[k]; ok {
					diff(av, bv, join(path, k), r, found)
				} else {
					found[join(path, k)] = true
				}
			}
			for k := range bm {
				if _, ok := am[k]; !ok {
					found[join(path, k)] = true
				}
			}
			return
		}
	}
	al, ok := a.([]any)
	bl, ok2 := b.([]any)
	if !ok || !ok2 {
		if canon(a) != canon(b) {
			found[path] = true
		}
		return
	}
	if len(al) != len(bl) {
		found[path] = true
		return
	}
	switch key := r.ListKeys[path]; key {
	case "":
	case "*":
		if canon(sorted(al)) != canon(sorted(bl)) {
			found[path] = true
		}
		return
	default:
		bi, err := index(bl, path, key)
		if err != nil {
			break // compare by position
		}
		ordered := make([]any, 0, len(al))
		for _, e := range al {
			m, _ := e.(map[string]any)
			i, ok := bi[canon(m[key])]
			if !ok {
				found[path] = true
				return
			}
			ordered = append(ordered, bl[i])
		}
		bl = ordered
	}
	for i := range al {
		diff(al[i], bl[i], path, r, found)
	}
}

func sorted(l []any) []any {
	out := append([]any(nil), l...)
	sort.Slice(out, func(i, j int) bool { return canon(out[i]) < canon(out[j]) })
	return out
}

// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package object

import "sort"

// Project returns remote seen through the shape of prior: fields that prior does
// not have are dropped, and managed fields that remote lacks become nil.
func Project(prior, remote any, r Rules) (any, error) {
	return project(prior, remote, "", r)
}

func project(prior, remote any, path string, r Rules) (any, error) {
	if r.ignored(path) {
		return prior, nil
	}
	switch p := prior.(type) {
	case map[string]any:
		rm, ok := remote.(map[string]any)
		if !ok {
			return remote, nil
		}
		out := make(map[string]any, len(p))
		for k, pv := range p {
			v, err := project(pv, rm[k], join(path, k), r)
			if err != nil {
				return nil, err
			}
			out[k] = v
		}
		return out, nil
	case []any:
		rl, ok := remote.([]any)
		if !ok {
			return remote, nil
		}
		switch key := r.ListKeys[path]; key {
		case "":
			return projectPositional(p, rl, path, r)
		case "*":
			return projectSet(p, rl), nil
		default:
			return projectKeyed(p, rl, path, key, r)
		}
	}
	return remote, nil
}

func projectPositional(prior, remote []any, path string, r Rules) (any, error) {
	out := make([]any, len(remote))
	for i, e := range remote {
		var err error
		if i < len(prior) {
			out[i], err = project(prior[i], e, path, r)
		} else {
			out[i], err = projectExtra(prior, e, path, r)
		}
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func projectKeyed(prior, remote []any, path, key string, r Rules) (any, error) {
	have, err := index(remote, path, key)
	if err != nil {
		return nil, err
	}
	want, err := index(prior, path, key)
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(remote))
	for _, p := range prior {
		i, ok := have[canon(p.(map[string]any)[key])]
		if !ok {
			continue
		}
		v, err := project(p, remote[i], path, r)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	var extra []string
	for k := range have {
		if _, ok := want[k]; !ok {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	for _, k := range extra {
		v, err := projectExtra(prior, remote[have[k]], path, r)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func projectSet(prior, remote []any) any {
	left := map[string][]any{}
	for _, e := range remote {
		left[canon(e)] = append(left[canon(e)], e)
	}
	out := make([]any, 0, len(remote))
	for _, p := range prior {
		c := canon(p)
		if n := len(left[c]); n > 0 {
			out = append(out, p)
			left[c] = left[c][:n-1]
		}
	}
	keys := make([]string, 0, len(left))
	for k := range left {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out = append(out, left[k]...)
	}
	return out
}

// projectExtra shows an element that has no configured counterpart with the
// fields the configured elements use, or in full when there are none.
func projectExtra(prior []any, remote any, path string, r Rules) (any, error) {
	var shape any
	for _, p := range prior {
		shape = Merge(shape, p)
	}
	if shape == nil {
		return remote, nil
	}
	// Ignored fields have no prior value to keep here, so show the remote one.
	return project(shape, remote, path, Rules{ListKeys: r.ListKeys})
}

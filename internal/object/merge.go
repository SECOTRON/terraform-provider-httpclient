// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package object

// Merge returns base with overlay on top. Objects merge field by field; lists
// and scalars are replaced. A nil overlay changes nothing. Inputs are not modified.
func Merge(base, overlay any) any {
	if overlay == nil {
		return base
	}
	b, ok := base.(map[string]any)
	o, ok2 := overlay.(map[string]any)
	if !ok || !ok2 {
		return overlay
	}
	out := make(map[string]any, len(b)+len(o))
	for k, v := range b {
		out[k] = v
	}
	for k, v := range o {
		if v == nil {
			out[k] = nil
			continue
		}
		out[k] = Merge(b[k], v)
	}
	return out
}

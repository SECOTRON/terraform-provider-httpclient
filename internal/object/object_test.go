// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package object

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"testing/quick"
)

func js(t *testing.T, s string) any {
	t.Helper()
	d := json.NewDecoder(strings.NewReader(s))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		t.Fatalf("%s: %v", s, err)
	}
	return v
}

func TestProject(t *testing.T) {
	keyed := Rules{ListKeys: map[string]string{"o": "id"}}
	set := Rules{ListKeys: map[string]string{"e": "*"}}
	for _, c := range []struct {
		name, prior, remote, want string
		rules                     Rules
	}{
		{"unmanaged dropped", `{"a":1}`, `{"a":1,"z":9}`, `{"a":1}`, Rules{}},
		{"missing is null", `{"a":1,"b":2}`, `{"a":1}`, `{"a":1,"b":null}`, Rules{}},
		{"nested unmanaged dropped", `{"a":{"b":1}}`, `{"a":{"b":2,"c":3}}`, `{"a":{"b":2}}`, Rules{}},
		{"type change is visible", `{"a":{"b":1}}`, `{"a":"x"}`, `{"a":"x"}`, Rules{}},
		{"keyed reorder", `{"o":[{"id":1},{"id":2}]}`, `{"o":[{"id":2,"v":true},{"id":1,"v":true}]}`, `{"o":[{"id":1},{"id":2}]}`, keyed},
		{"keyed removal", `{"o":[{"id":1},{"id":2}]}`, `{"o":[{"id":2}]}`, `{"o":[{"id":2}]}`, keyed},
		{"extra element uses union of configured fields", `{"o":[{"id":1}]}`, `{"o":[{"id":1},{"id":3,"v":true}]}`, `{"o":[{"id":1},{"id":3}]}`, keyed},
		{"extra positional element", `{"o":[{"id":1}]}`, `{"o":[{"id":1},{"id":3,"v":true}]}`, `{"o":[{"id":1},{"id":3}]}`, Rules{}},
		{"extra into empty list shown in full", `{"o":[]}`, `{"o":[{"id":3,"v":true}]}`, `{"o":[{"id":3,"v":true}]}`, keyed},
		{"scalar set", `{"e":["a","b"]}`, `{"e":["b","a"]}`, `{"e":["a","b"]}`, set},
		{"scalar set with extra", `{"e":["b"]}`, `{"e":["c","a","b"]}`, `{"e":["b","a","c"]}`, set},
		{"unkeyed is positional", `{"e":["a","b"]}`, `{"e":["b","a"]}`, `{"e":["b","a"]}`, Rules{}},
		{"ignored keeps prior", `{"a":1,"p":"x"}`, `{"a":1,"p":"***"}`, `{"a":1,"p":"x"}`, Rules{Ignore: []string{"p"}}},
		{"ignored and missing keeps prior", `{"p":"x"}`, `{}`, `{"p":"x"}`, Rules{Ignore: []string{"p"}}},
		{"ignored is not borrowed by an extra element", `{"o":[{"id":1,"p":"x"}]}`, `{"o":[{"id":1,"p":"r1"},{"id":2,"p":"r2"}]}`,
			`{"o":[{"id":1,"p":"x"},{"id":2,"p":"r2"}]}`, Rules{ListKeys: keyed.ListKeys, Ignore: []string{"o.p"}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := Project(js(t, c.prior), js(t, c.remote), c.rules)
			if err != nil {
				t.Fatal(err)
			}
			if want := js(t, c.want); !reflect.DeepEqual(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func TestProjectKeyErrors(t *testing.T) {
	r := Rules{ListKeys: map[string]string{"o": "id"}}
	for name, remote := range map[string]string{
		"duplicate": `{"o":[{"id":1},{"id":1}]}`,
		"no key":    `{"o":[{"x":1}]}`,
	} {
		_, err := Project(js(t, `{"o":[{"id":1}]}`), js(t, remote), r)
		if err == nil || !strings.Contains(err.Error(), `"o"`) || !strings.Contains(err.Error(), `"id"`) {
			t.Errorf("%s: error must name path and key, got %v", name, err)
		}
	}
}

func randomValue(r *rand.Rand, depth int) any {
	switch n := r.Intn(7); {
	case n == 0:
		return nil
	case n == 1:
		return r.Intn(2) == 0
	case n == 2:
		return json.Number(fmt.Sprint(r.Intn(1000)))
	case n == 3 || depth == 0:
		return fmt.Sprint("s", r.Intn(50))
	case n == 4:
		out := make([]any, r.Intn(4))
		for i := range out {
			out[i] = randomValue(r, depth-1)
		}
		return out
	default:
		out := map[string]any{}
		for i := r.Intn(4); i > 0; i-- {
			out[fmt.Sprint("k", r.Intn(6))] = randomValue(r, depth-1)
		}
		return out
	}
}

func TestProjectIdentity(t *testing.T) {
	f := func(seed int64) bool {
		v := randomValue(rand.New(rand.NewSource(seed)), 4)
		p, err := Project(v, v, Rules{})
		return err == nil && len(Diff(v, p, Rules{})) == 0
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 2000}); err != nil {
		t.Error(err)
	}
}

func TestDiff(t *testing.T) {
	r := Rules{ListKeys: map[string]string{"o": "id", "e": "*"}}
	for _, c := range []struct {
		name, a, b string
		want       []string
	}{
		{"equal", `{"a":1}`, `{"a":1}`, nil},
		{"equal numbers in different notation", `{"a":1.0,"b":100}`, `{"a":1,"b":1e2}`, nil},
		{"nested", `{"a":{"b":1,"c":2},"d":1}`, `{"a":{"b":2,"c":2},"d":2}`, []string{"a.b", "d"}},
		{"added and removed", `{"a":1}`, `{"b":1}`, []string{"a", "b"}},
		{"keyed reorder", `{"o":[{"id":1},{"id":2}]}`, `{"o":[{"id":2},{"id":1}]}`, nil},
		{"keyed change", `{"o":[{"id":1,"v":1},{"id":2,"v":1}]}`, `{"o":[{"id":2,"v":9},{"id":1,"v":1}]}`, []string{"o.v"}},
		{"keyed add", `{"o":[{"id":1}]}`, `{"o":[{"id":1},{"id":2}]}`, []string{"o"}},
		{"set reorder", `{"e":[1,2]}`, `{"e":[2,1]}`, nil},
		{"set change", `{"e":[1,2]}`, `{"e":[2,3]}`, []string{"e"}},
		{"positional", `{"p":[1,2]}`, `{"p":[2,1]}`, []string{"p"}},
		{"root", `1`, `2`, []string{""}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := Diff(js(t, c.a), js(t, c.b), r); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestMerge(t *testing.T) {
	base := js(t, `{"a":{"b":1,"c":2},"l":[1,2]}`)
	got := Merge(base, js(t, `{"a":{"b":9},"l":[3],"n":null}`))
	if want := js(t, `{"a":{"b":9,"c":2},"l":[3],"n":null}`); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if !reflect.DeepEqual(base, js(t, `{"a":{"b":1,"c":2},"l":[1,2]}`)) {
		t.Error("Merge changed its input")
	}
	if got := Merge(base, nil); !reflect.DeepEqual(got, base) {
		t.Errorf("nil overlay: %v", got)
	}
}

func TestCovers(t *testing.T) {
	for _, c := range []struct {
		rule, path string
		want       bool
	}{
		{"Owners", "Owners", true}, {"Owners", "Owners.ObjectId", true}, {"Owners.ObjectId", "Owners", true},
		{"Own", "Owners", false}, {"a.b", "a.c", false}, {"a", "", true},
	} {
		if got := Covers(c.rule, c.path); got != c.want {
			t.Errorf("Covers(%q, %q) = %v", c.rule, c.path, got)
		}
	}
}

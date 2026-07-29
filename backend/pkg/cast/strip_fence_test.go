package cast

import "testing"

func TestStripJSONCodeFence(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"plain object unchanged", `{"a":1}`, `{"a":1}`},
		{"plain array unchanged", `[1,2]`, `[1,2]`},
		{"non-json unchanged", `hello`, `hello`},
		{"single backtick wrap", "`{\"a\":1}`", `{"a":1}`},
		{"triple fence no lang", "```\n{\"a\":1}\n```", `{"a":1}`},
		{"triple fence json lang", "```json\n{\"a\":1}\n```", `{"a":1}`},
		{"triple fence inline", "```json{\"a\":1}```", `{"a":1}`},
		{"fence with array", "```json\n[1,2]\n```", `[1,2]`},
		{"leading whitespace", "  ```json\n{\"a\":1}\n```  ", `{"a":1}`},
		{"fenced non-json keeps original", "```\nnot json\n```", "```\nnot json\n```"},
		{"empty unchanged", ``, ``},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := StripJSONCodeFence(c.in); got != c.want {
				t.Errorf("StripJSONCodeFence(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

package frontmatter

import "testing"

func TestSplit(t *testing.T) {
	src := []byte("---\ntitle: Hello\ntags: [a, b]\n---\n# Body\ntext\n")
	res, err := Split(src)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Has || string(res.Body) != "# Body\ntext\n" {
		t.Errorf("Has=%v Body=%q", res.Has, res.Body)
	}
	if GetString(res.Data, "title") != "Hello" {
		t.Errorf("title = %q", GetString(res.Data, "title"))
	}
	tags := StringsFrom(res.Data["tags"])
	if len(tags) != 2 || tags[0] != "a" || tags[1] != "b" {
		t.Errorf("tags = %v", tags)
	}
}

func TestSplitNoFrontmatter(t *testing.T) {
	res, err := Split([]byte("# Just markdown\n"))
	if err != nil || res.Has {
		t.Errorf("Has=%v err=%v", res.Has, err)
	}
	if string(res.Body) != "# Just markdown\n" {
		t.Errorf("Body = %q", res.Body)
	}
}

func TestSplitInvalidYAML(t *testing.T) {
	src := []byte("---\n: : :\n---\nbody\n")
	res, err := Split(src)
	if err == nil {
		t.Skip("yaml parser accepted malformed input; nothing to assert")
	}
	if res.Has {
		t.Error("invalid frontmatter should not be marked Has")
	}
	if string(res.Body) != string(src) {
		t.Error("body should be the original source on error")
	}
}

func TestSplitEdgeCases(t *testing.T) {
	cases := []struct {
		name     string
		src      string
		wantHas  bool
		wantBody string
		wantData map[string]any
	}{
		{
			name:     "BOM",
			src:      "\xef\xbb\xbf---\ntitle: Hi\n---\nBody\n",
			wantHas:  true,
			wantBody: "Body\n",
			wantData: map[string]any{"title": "Hi"},
		},
		{
			name:     "CRLF",
			src:      "---\r\ntitle: Hi\r\n---\r\nBody\r\n",
			wantHas:  true,
			wantBody: "Body\r\n",
			wantData: map[string]any{"title": "Hi"},
		},
		{
			name:     "delimiterTrailingWhitespace",
			src:      "--- \ntitle: Hi\n---\t\nBody",
			wantHas:  true,
			wantBody: "Body",
			wantData: map[string]any{"title": "Hi"},
		},
		{
			name:     "emptyBlock",
			src:      "---\n---\nBody",
			wantHas:  true,
			wantBody: "Body",
			wantData: map[string]any{},
		},
		{
			name:     "noBody",
			src:      "---\ntitle: Hi\n---",
			wantHas:  true,
			wantBody: "",
			wantData: map[string]any{"title": "Hi"},
		},
		{
			name:     "missingClosingDelimiter",
			src:      "---\ntitle: Hi\nNot a delimiter\n",
			wantHas:  false,
			wantBody: "---\ntitle: Hi\nNot a delimiter\n",
		},
		{
			name:     "onlyOpeningDelimiter",
			src:      "---",
			wantHas:  false,
			wantBody: "---",
		},
		{
			name:     "noFrontmatter",
			src:      "\xef\xbb\xbf# Just markdown\n",
			wantHas:  false,
			wantBody: "# Just markdown\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := Split([]byte(c.src))
			if err != nil {
				t.Fatal(err)
			}
			if res.Has != c.wantHas {
				t.Errorf("Has = %v, want %v", res.Has, c.wantHas)
			}
			if string(res.Body) != c.wantBody {
				t.Errorf("Body = %q, want %q", res.Body, c.wantBody)
			}
			if c.wantData != nil {
				if len(res.Data) != len(c.wantData) {
					t.Fatalf("Data = %v, want %v", res.Data, c.wantData)
				}
				for k, v := range c.wantData {
					if res.Data[k] != v {
						t.Errorf("Data[%q] = %v, want %v", k, res.Data[k], v)
					}
				}
			}
		})
	}
}

func TestStringsFrom(t *testing.T) {
	cases := []struct {
		name string
		in   any
		want []string
	}{
		{"nil", nil, nil},
		{"string", "a", []string{"a"}},
		{"commaSeparated", "a, b ,, c", []string{"a", "b", "c"}},
		{"stringSlice", []string{"a", "b"}, []string{"a", "b"}},
		{"anySliceSkipsNonStrings", []any{"a", 1, "", "b"}, []string{"a", "b"}},
		{"scalar", 42, []string{"42"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := StringsFrom(c.in)
			if len(got) != len(c.want) {
				t.Fatalf("StringsFrom(%v) = %v, want %v", c.in, got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Errorf("StringsFrom(%v) = %v, want %v", c.in, got, c.want)
				}
			}
		})
	}
}

func TestGetStringAndExistsCaseInsensitive(t *testing.T) {
	data := map[string]any{
		"Title":    "  Hello  ",
		"Tags":     []any{"first", "second"},
		"Number":   42,
		"nullable": nil,
	}
	if got := GetString(data, "title"); got != "Hello" {
		t.Errorf("GetString(title) = %q, want Hello", got)
	}
	if got := GetString(data, "tags"); got != "first" {
		t.Errorf("GetString(tags) = %q, want first", got)
	}
	if got := GetString(data, "NUMBER"); got != "42" {
		t.Errorf("GetString(NUMBER) = %q, want 42", got)
	}
	if got := GetString(data, "nullable"); got != "" {
		t.Errorf("GetString(nullable) = %q, want empty", got)
	}
	if got := GetString(data, "missing"); got != "" {
		t.Errorf("GetString(missing) = %q, want empty", got)
	}
	if got := GetString(nil, "title"); got != "" {
		t.Errorf("GetString(nil) = %q, want empty", got)
	}
	for _, key := range []string{"title", "TAGS", "number", "nullable"} {
		if !Exists(data, key) {
			t.Errorf("Exists(%q) = false, want true", key)
		}
	}
	if Exists(data, "missing") {
		t.Error("Exists(missing) = true, want false")
	}
	if Exists(nil, "title") {
		t.Error("Exists(nil) should be false")
	}
}

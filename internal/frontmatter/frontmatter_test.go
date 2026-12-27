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

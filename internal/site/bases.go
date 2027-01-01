package site

// This file defines the Obsidian Bases (.base) schema and decodes its YAML.
// Expression evaluation is split across bases_expr.go (context and built-ins),
// bases_expr_lex.go, bases_expr_parse.go and bases_values.go; filtering and
// sorting live in bases_query.go and HTML rendering in bases_render.go.

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// baseSort is one sort key of a base view. Direction is upper-case "ASC" or
// "DESC".
type baseSort struct {
	Property  string
	Direction string
}

// baseView is one rendered view of a base. Filters are evaluated on top of the
// base-level filters; Order is the column/property order shown by the view.
type baseView struct {
	Type string
	Name string
	// NameImplicit is true when Name was derived from the view type because the
	// base did not supply one; display labels localize such names.
	NameImplicit bool
	Filters      any
	Order        []string
	Sort         []baseSort
	Limit        int
}

// baseDef is a parsed .base definition.
type baseDef struct {
	Filters    any
	Formulas   map[string]string
	Properties map[string]string
	Views      []baseView
}

const defaultBaseViewType = "table"

func asMap(v any) map[string]any {
	switch x := v.(type) {
	case map[string]any:
		return x
	case map[any]any:
		out := map[string]any{}
		for k, vv := range x {
			out[fmt.Sprint(k)] = vv
		}
		return out
	}
	return nil
}

func asStringSlice(v any) []string {
	var out []string
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			out = append(out, fmt.Sprint(e))
		}
	case []string:
		return append([]string(nil), x...)
	case string:
		if x != "" {
			out = append(out, x)
		}
	}
	return out
}

func parseBaseDef(raw map[string]any) *baseDef {
	bd := &baseDef{
		Filters:    raw["filters"],
		Formulas:   parseBaseFormulas(raw["formulas"]),
		Properties: parseBaseProperties(raw["properties"]),
		Views:      parseBaseViews(raw["views"]),
	}
	if len(bd.Views) == 0 {
		bd.Views = defaultBaseViews()
	}
	return bd
}

func defaultBaseViews() []baseView {
	return []baseView{{
		Type:         defaultBaseViewType,
		Name:         "Table",
		NameImplicit: true,
		Order:        []string{"file.name"},
	}}
}

func parseBaseFormulas(v any) map[string]string {
	out := map[string]string{}
	for k, expr := range asMap(v) {
		out[k] = fmt.Sprint(expr)
	}
	return out
}

func parseBaseProperties(v any) map[string]string {
	out := map[string]string{}
	for k, pv := range asMap(v) {
		pm := asMap(pv)
		if pm == nil {
			continue
		}
		if displayName, ok := pm["displayName"].(string); ok {
			out[k] = displayName
		}
	}
	return out
}

func parseBaseViews(v any) []baseView {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []baseView
	for _, item := range list {
		vm := asMap(item)
		if vm == nil {
			continue
		}
		out = append(out, parseBaseView(vm))
	}
	return out
}

func parseBaseView(vm map[string]any) baseView {
	v := baseView{
		// Type is lower-cased before the empty/"<nil>" fallback check, so a
		// literal "<Nil>" string in YAML also falls back (historical).
		Type:    strings.ToLower(fmt.Sprint(vm["type"])),
		Name:    baseYAMLText(vm["name"]),
		Filters: vm["filters"],
		Order:   asStringSlice(vm["order"]),
		Sort:    parseBaseSorts(vm["sort"]),
	}
	if v.Type == "" || v.Type == "<nil>" {
		v.Type = defaultBaseViewType
	}
	if v.Name == "" {
		// Keep the historical English fallback for view matching/sorting, but
		// remember that the name was not user-supplied so display can be
		// localized (UIText.ViewTypeName).
		v.Name = v.Type
		v.NameImplicit = true
	}
	switch lim := vm["limit"].(type) {
	case int:
		v.Limit = lim
	case float64:
		v.Limit = int(lim)
	}
	return v
}

func parseBaseSorts(v any) []baseSort {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []baseSort
	for _, item := range list {
		sm := asMap(item)
		if sm == nil {
			continue
		}
		dir := strings.ToUpper(baseYAMLText(sm["direction"]))
		if dir != "DESC" {
			dir = "ASC"
		}
		out = append(out, baseSort{Property: fmt.Sprint(sm["property"]), Direction: dir})
	}
	return out
}

func parseBaseYAML(raw []byte) (*baseDef, error) {
	var def map[string]any
	if err := yaml.Unmarshal(raw, &def); err != nil {
		return nil, fmt.Errorf("parse base: %w", err)
	}
	return parseBaseDef(def), nil
}

// baseYAMLText returns the scalar YAML value as text. An absent value and the
// literal string "<nil>" both yield "", matching the historical
// fmt.Sprint-then-check-against-"<nil>" parsing behavior.
func baseYAMLText(v any) string {
	s := fmt.Sprint(v)
	if s == "<nil>" {
		return ""
	}
	return s
}

// selectViews returns the views to render. A non-empty viewName selects the
// matching view(s) case-insensitively; when nothing matches the first view is
// used, mirroring ![[File.base#View]] in Obsidian.
func (bd *baseDef) selectViews(viewName string) []baseView {
	vn := strings.TrimSpace(viewName)
	if vn == "" {
		return bd.Views
	}
	var matched []baseView
	for _, v := range bd.Views {
		if strings.EqualFold(strings.TrimSpace(v.Name), vn) {
			matched = append(matched, v)
		}
	}
	if len(matched) > 0 {
		return matched
	}
	if len(bd.Views) == 0 {
		return nil
	}
	return bd.Views[:1]
}

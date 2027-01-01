package site

// Obsidian .canvas JSON model and color decoding. Layout and edge geometry live
// in canvas_geometry.go; HTML rendering lives in canvas_render.go.

import (
	"encoding/json"
	"fmt"
	"strings"
)

type canvasColorValue string

// UnmarshalJSON accepts the three forms Obsidian writes for a color: a numeric
// preset token (1..6), its quoted string form, a CSS color string, or null.
// Anything that is not valid JSON for a string is kept verbatim with quotes
// trimmed; canvasColor later decides what is actually a color.
func (c *canvasColorValue) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" {
		*c = ""
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		var v string
		if err := json.Unmarshal(b, &v); err == nil {
			*c = canvasColorValue(v)
			return nil
		}
	}
	*c = canvasColorValue(strings.Trim(s, `"`))
	return nil
}

type canvasNode struct {
	ID      string           `json:"id"`
	Type    string           `json:"type"`
	Text    string           `json:"text"`
	File    string           `json:"file"`
	Subpath string           `json:"subpath"`
	URL     string           `json:"url"`
	Label   string           `json:"label"`
	Color   canvasColorValue `json:"color"`
	X       float64          `json:"x"`
	Y       float64          `json:"y"`
	Width   float64          `json:"width"`
	Height  float64          `json:"height"`
}

type canvasEdge struct {
	ID       string           `json:"id"`
	FromNode string           `json:"fromNode"`
	ToNode   string           `json:"toNode"`
	FromSide string           `json:"fromSide"`
	ToSide   string           `json:"toSide"`
	FromEnd  string           `json:"fromEnd"`
	ToEnd    string           `json:"toEnd"`
	Label    string           `json:"label"`
	Color    canvasColorValue `json:"color"`
}

type canvasFile struct {
	Nodes []canvasNode `json:"nodes"`
	Edges []canvasEdge `json:"edges"`
}

// decodeCanvas parses the JSON body of a .canvas file.
func decodeCanvas(raw []byte) (*canvasFile, error) {
	var cf canvasFile
	if err := json.Unmarshal(raw, &cf); err != nil {
		return nil, fmt.Errorf("parse canvas: %w", err)
	}
	return &cf, nil
}

// canvasPalette maps Obsidian's numeric color tokens ("1".."6") to its preset
// palette. Tokens outside this table and non-# strings render uncolored.
var canvasPalette = map[string]string{
	"1": "#fb464c",
	"2": "#e9973f",
	"3": "#e0de71",
	"4": "#44cf6e",
	"5": "#53dfdd",
	"6": "#a882ff",
}

// canvasColor resolves a stored color value: a raw "#rrggbb" passes through,
// a numeric token is looked up in canvasPalette, and anything else (including
// a named color Obsidian may store) resolves to "".
func canvasColor(c canvasColorValue) string {
	s := strings.TrimSpace(string(c))
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "#") {
		return s
	}
	return canvasPalette[s]
}

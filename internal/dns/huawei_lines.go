package dns

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"strings"
	"sync"
)

// huawei_line.json is the static Huawei Cloud DNS line hierarchy published by
// netcccyun/dnsmgr (MIT License). Huawei does not expose the full province and
// carrier hierarchy through ListPublicZoneLines, so the public line list is
// mapped from this data file.
//
//go:embed data/huawei_line.json
var huaweiLinesData []byte

var (
	huaweiLinesOnce  sync.Once
	huaweiLinesCache []Line
)

// huaweiStaticLines returns a copy of the Huawei Cloud DNS line hierarchy.
func huaweiStaticLines() []Line {
	huaweiLinesOnce.Do(func() {
		huaweiLinesCache = parseHuaweiLines(huaweiLinesData)
	})
	return append([]Line(nil), huaweiLinesCache...)
}

// parseHuaweiLines decodes the ordered JSON object
// {"lineId":{"name":"...","parent":null|"parentId"}} into lines while
// preserving the source order.
func parseHuaweiLines(raw []byte) []Line {
	fallback := []Line{{ID: huaweiDefaultLineID, Name: huaweiDefaultLineName}}
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return fallback
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return fallback
	}
	lines := make([]Line, 0, 512)
	seen := map[string]bool{}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return fallback
		}
		id, _ := keyTok.(string)
		id = strings.TrimSpace(id)
		var item struct {
			Name   string  `json:"name"`
			Parent *string `json:"parent"`
		}
		if err := dec.Decode(&item); err != nil {
			return fallback
		}
		if id == "" || seen[id] {
			continue
		}
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = id
		}
		parent := ""
		if item.Parent != nil {
			parent = strings.TrimSpace(*item.Parent)
		}
		if parent == id {
			parent = ""
		}
		seen[id] = true
		lines = append(lines, Line{ID: id, Name: name, Parent: parent})
	}
	if len(lines) == 0 {
		return fallback
	}
	for i := range lines {
		if lines[i].Parent != "" && !seen[lines[i].Parent] {
			lines[i].Parent = ""
		}
	}
	if !seen[huaweiDefaultLineID] {
		lines = append([]Line{{ID: huaweiDefaultLineID, Name: huaweiDefaultLineName}}, lines...)
	}
	return lines
}

package dns

import (
	"testing"

	dnspod "github.com/go-acme/tencentclouddnspod/v20210323"
)

func TestHuaweiStaticLinesHierarchy(t *testing.T) {
	lines := huaweiStaticLines()
	if len(lines) < 400 {
		t.Fatalf("expected full huawei line hierarchy, got %d lines", len(lines))
	}
	if lines[0].ID != huaweiDefaultLineID || lines[0].Name != "全网默认" {
		t.Fatalf("unexpected first huawei line: %+v", lines[0])
	}
	byID := map[string]Line{}
	for _, line := range lines {
		if line.ID == "" || line.Name == "" {
			t.Fatalf("invalid line: %+v", line)
		}
		if _, exists := byID[line.ID]; exists {
			t.Fatalf("duplicate line id %q", line.ID)
		}
		byID[line.ID] = line
	}
	children := 0
	for _, line := range lines {
		if line.Parent == "" {
			continue
		}
		children++
		if line.Parent == line.ID {
			t.Fatalf("line %q is its own parent", line.ID)
		}
		if _, ok := byID[line.Parent]; !ok {
			t.Fatalf("line %q has missing parent %q", line.ID, line.Parent)
		}
	}
	if children == 0 {
		t.Fatal("expected hierarchical parent references in huawei lines")
	}
	// Returned slice must be a copy.
	lines[0].Name = "mutated"
	if huaweiStaticLines()[0].Name != "全网默认" {
		t.Fatal("huaweiStaticLines leaked internal cache")
	}
}

func TestParseHuaweiLinesHandlesBrokenData(t *testing.T) {
	raw := []byte(`{
		"default_view": {"name": "全网默认", "parent": null},
		"root": {"name": "Root", "parent": null},
		"child": {"name": "Child", "parent": "root"},
		"orphan": {"name": "Orphan", "parent": "missing"},
		"self": {"name": "Self", "parent": "self"}
	}`)
	lines := parseHuaweiLines(raw)
	want := []Line{
		{ID: "default_view", Name: "全网默认"},
		{ID: "root", Name: "Root"},
		{ID: "child", Name: "Child", Parent: "root"},
		{ID: "orphan", Name: "Orphan"},
		{ID: "self", Name: "Self"},
	}
	if len(lines) != len(want) {
		t.Fatalf("got %d lines, want %d: %+v", len(lines), len(want), lines)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("line[%d] = %+v, want %+v", i, lines[i], want[i])
		}
	}
	if fallback := parseHuaweiLines([]byte("not json")); len(fallback) != 1 || fallback[0].ID != huaweiDefaultLineID {
		t.Fatalf("unexpected fallback: %+v", fallback)
	}
}

func TestFlattenTencentLineItems(t *testing.T) {
	strPtr := func(v string) *string { return &v }
	boolPtr := func(v bool) *bool { return &v }
	items := []*dnspod.LineItem{
		{LineId: strPtr("0"), LineName: strPtr("默认"), Useful: boolPtr(true)},
		{LineId: strPtr("1"), LineName: strPtr("电信"), Useful: boolPtr(true), SubGroup: []*dnspod.LineItem{
			{LineId: strPtr("10"), LineName: strPtr("电信_北京"), Useful: boolPtr(true)},
			{LineId: strPtr("11"), LineName: strPtr("电信_高套餐"), Useful: boolPtr(false), SubGroup: []*dnspod.LineItem{
				{LineId: strPtr("12"), LineName: strPtr("隐藏子线路"), Useful: boolPtr(true)},
			}},
		}},
		{LineId: strPtr("2"), LineName: strPtr("联通"), Useful: boolPtr(false)},
		{LineId: strPtr("1"), LineName: strPtr("重复线路"), Useful: boolPtr(true)},
		{LineId: strPtr(""), LineName: strPtr("无效线路"), Useful: boolPtr(true)},
	}
	lines := []Line{{ID: tencentDefaultLineID, Name: "默认"}}
	seen := map[string]bool{tencentDefaultLineID: true}
	flattenTencentLineItems(&lines, seen, "", items)
	want := []Line{
		{ID: "0", Name: "默认"},
		{ID: "1", Name: "电信"},
		{ID: "10", Name: "电信_北京", Parent: "1"},
	}
	if len(lines) != len(want) {
		t.Fatalf("got %d lines, want %d: %+v", len(lines), len(want), lines)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("line[%d] = %+v, want %+v", i, lines[i], want[i])
		}
	}
}

func TestResolveLineName(t *testing.T) {
	names := map[string]string{"default_view": huaweiDefaultLineName}
	if got := resolveLineName("default_view", "default_view", names); got != huaweiDefaultLineName {
		t.Fatalf("raw id name not mapped: %q", got)
	}
	if got := resolveLineName("default_view", "", names); got != huaweiDefaultLineName {
		t.Fatalf("empty name not mapped: %q", got)
	}
	if got := resolveLineName("Dianxin", "电信", names); got != "电信" {
		t.Fatalf("explicit name overwritten: %q", got)
	}
}

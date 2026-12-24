package ui

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type schemaNode struct {
	Required   []string              `json:"required"`
	Properties map[string]schemaNode `json:"properties"`
	Ref        string                `json:"$ref"`
	Items      *schemaNode           `json:"items"`
	Else       *schemaNode           `json:"else"`
	Defs       map[string]schemaNode `json:"$defs"`
}

func loadSchema(t *testing.T) schemaNode {
	t.Helper()
	var root map[string]any
	if err := json.Unmarshal(layoutsSchema, &root); err != nil {
		t.Fatal(err)
	}
	if root["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
		t.Errorf("$schema: %v", root["$schema"])
	}
	var s schemaNode
	if err := json.Unmarshal(layoutsSchema, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func (s schemaNode) resolve(root schemaNode) schemaNode {
	if name, ok := strings.CutPrefix(s.Ref, "#/$defs/"); ok {
		return root.Defs[name]
	}
	return s
}

func yamlFields(typ reflect.Type) []string {
	var names []string
	for f := range typ.Fields() {
		tag := strings.Split(f.Tag.Get("yaml"), ",")[0]
		if tag != "-" && tag != "" {
			names = append(names, tag)
		}
	}
	slices.Sort(names)
	return names
}

func TestSchemaMatchesGoStructs(t *testing.T) {
	root := loadSchema(t)
	for name, typ := range map[string]reflect.Type{
		"layout":  reflect.TypeFor[Layout](),
		"source":  reflect.TypeFor[LayoutSource](),
		"device":  reflect.TypeFor[LayoutDevice](),
		"element": reflect.TypeFor[LayoutElement](),
		"size":    reflect.TypeFor[LayoutSize](),
	} {
		var got []string
		for k := range root.Defs[name].Properties {
			got = append(got, k)
		}
		slices.Sort(got)
		if want := yamlFields(typ); !slices.Equal(got, want) {
			t.Errorf("%s: schema properties %v, Go fields %v", name, got, want)
		}
	}
}

// checkNode verifies keys and required fields of a decoded YAML value against
// the schema; it is a small subset of validation, enough to catch drift.
func checkNode(t *testing.T, root, s schemaNode, v any, path string) {
	t.Helper()
	s = s.resolve(root)
	switch v := v.(type) {
	case map[string]any:
		for k, child := range v {
			p, ok := s.Properties[k]
			if !ok {
				t.Errorf("%s: key %q is not in the schema", path, k)
				continue
			}
			checkNode(t, root, p, child, path+"."+k)
		}
		required := s.Required
		if s.Else != nil && v["enabled"] != false {
			required = append(slices.Clone(required), s.Else.Required...)
		}
		for _, k := range required {
			if _, ok := v[k]; !ok {
				t.Errorf("%s: missing required %q", path, k)
			}
		}
	case []any:
		if s.Items == nil {
			return
		}
		for _, item := range v {
			checkNode(t, root, *s.Items, item, path+"[]")
		}
	}
}

func TestBundledLayoutsMatchSchema(t *testing.T) {
	root := loadSchema(t)
	var doc any
	if err := yaml.Unmarshal([]byte(bundledLayouts), &doc); err != nil {
		t.Fatal(err)
	}
	checkNode(t, root, root, doc, "layouts.yaml")
	if !strings.Contains(bundledLayouts, "$schema=layouts.schema.json") {
		t.Error("bundled layouts.yaml does not reference the schema")
	}
}

func TestSchemaEndpoint(t *testing.T) {
	rec := newRig([]string{testHost}).do("GET", "/layouts.schema.json", "")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/schema+json" || rec.Body.String() != string(layoutsSchema) {
		t.Fatalf("schema endpoint: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}

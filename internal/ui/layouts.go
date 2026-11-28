package ui

import (
	_ "embed"
	"fmt"
	"io"
	"math"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"stream-deck-plus-emulator/internal/deck"
)

//go:embed layouts.yaml
var bundledLayouts string

//go:embed layouts.schema.json
var layoutsSchema []byte

type LayoutSource struct {
	VendorID  uint16 `yaml:"vendorId" json:"vendorId"`
	ProductID uint16 `yaml:"productId" json:"productId"`
	ModelID   string `yaml:"modelId,omitempty" json:"modelId,omitempty"`
}

// LayoutElement positions a control in canvas units. Count and Columns expand
// consecutive source indices into a grid when reading YAML.
type LayoutElement struct {
	Type    string  `yaml:"type" json:"type"`
	Index   int     `yaml:"index,omitempty" json:"index"`
	X       float64 `yaml:"x" json:"x"`
	Y       float64 `yaml:"y" json:"y"`
	Width   float64 `yaml:"width" json:"width"`
	Height  float64 `yaml:"height" json:"height"`
	Count   *int    `yaml:"count,omitempty" json:"-"`
	Columns *int    `yaml:"columns,omitempty" json:"-"`
	GapX    float64 `yaml:"gapX,omitempty" json:"-"`
	GapY    float64 `yaml:"gapY,omitempty" json:"-"`
}

// LayoutSize is a display size in device pixels.
type LayoutSize struct {
	W int `yaml:"w" json:"w"`
	H int `yaml:"h" json:"h"`
}

// LayoutDevice carries the USB and protocol data a layout cannot express. Key,
// dial and touch key counts and the presence of a strip or screen come from the
// elements; the vendor and product ids come from the layout's source.
type LayoutDevice struct {
	Protocol      string     `yaml:"protocol,omitempty"`
	Columns       int        `yaml:"columns"`
	KeySize       int        `yaml:"keySize"`
	Panel         LayoutSize `yaml:"panel,omitempty"`
	Strip         LayoutSize `yaml:"strip,omitempty"`
	Screen        LayoutSize `yaml:"screen,omitempty"`
	Rotated       bool       `yaml:"rotated,omitempty"`
	QuarterTurn   bool       `yaml:"quarterTurn,omitempty"`
	KnobPlacement string     `yaml:"knobPlacement,omitempty"`
	Manufacturer  string     `yaml:"manufacturer,omitempty"`
	Serial        string     `yaml:"serial,omitempty"`
	FirmwareAP2   string     `yaml:"firmwareAP2,omitempty"`
	UnitInfoTail  []byte     `yaml:"unitInfoTail,omitempty"`
}

// Layout is a browser view. With a Device block it also defines an emulated USB
// device named by its ID; without one it is another view of the device its
// source selects. Enabled false hides the entry.
type Layout struct {
	ID       string          `yaml:"id" json:"id"`
	Name     string          `yaml:"name" json:"name"`
	Enabled  *bool           `yaml:"enabled,omitempty" json:"-"`
	Source   LayoutSource    `yaml:"source" json:"source"`
	Device   *LayoutDevice   `yaml:"device,omitempty" json:"-"`
	SourceID string          `yaml:"-" json:"sourceId"`
	Width    float64         `yaml:"width" json:"width"`
	Height   float64         `yaml:"height" json:"height"`
	Elements []LayoutElement `yaml:"elements" json:"elements"`
}

func (l Layout) disabled() bool { return l.Enabled != nil && !*l.Enabled }

var layoutID = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// Catalog is the resolved set of emulated devices, in bus order, and the views
// of them.
type Catalog struct {
	Models  []deck.Model
	Layouts []Layout
}

// DefaultLayouts returns the bundled layouts, unresolved.
func DefaultLayouts() ([]Layout, error) {
	return ParseLayouts(strings.NewReader(bundledLayouts))
}

// DefaultCatalog resolves the bundled layouts.
func DefaultCatalog() (Catalog, error) {
	layouts, err := DefaultLayouts()
	if err != nil {
		return Catalog{}, err
	}
	return Resolve(layouts)
}

// ParseLayouts decodes one YAML document and checks ids. Everything that needs
// the other layouts waits for Resolve.
func ParseLayouts(r io.Reader) ([]Layout, error) {
	var config struct {
		Layouts []Layout `yaml:"layouts"`
	}
	data, err := io.ReadAll(io.LimitReader(r, (1<<20)+1))
	if err != nil {
		return nil, fmt.Errorf("layouts: %w", err)
	}
	if len(data) > 1<<20 {
		return nil, fmt.Errorf("layouts: file exceeds 1 MiB")
	}
	decoder := yaml.NewDecoder(strings.NewReader(string(data)))
	decoder.KnownFields(true)
	if err := decoder.Decode(&config); err != nil {
		return nil, fmt.Errorf("layouts: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("layouts: expected one YAML document, got %v", err)
	}
	if len(config.Layouts) == 0 {
		return nil, fmt.Errorf("layouts: no layouts defined")
	}
	seen := map[string]bool{}
	for _, l := range config.Layouts {
		if !layoutID.MatchString(l.ID) || seen[l.ID] {
			return nil, fmt.Errorf("layouts: invalid or duplicate id %q", l.ID)
		}
		seen[l.ID] = true
		if !l.disabled() && strings.TrimSpace(l.Name) == "" {
			return nil, fmt.Errorf("layout %q: name is required", l.ID)
		}
	}
	return config.Layouts, nil
}

// Resolve rejects unknown devices, incomplete mappings and unsafe geometry
// before any configuration reaches the browser. Entries with a device block
// become emulated devices; the rest are views of them. Disabled entries are
// dropped, along with the views of a disabled device.
func Resolve(layouts []Layout) (Catalog, error) {
	var cat Catalog
	var hidden []Layout
	var views []Layout
	serials := map[string]string{}
	for _, in := range layouts {
		l := in
		switch {
		case l.disabled():
			if l.Device != nil {
				hidden = append(hidden, l)
			}
			continue
		case l.Device == nil:
			views = append(views, l)
			continue
		}
		m, err := deviceModel(l, len(cat.Models)+1)
		if err != nil {
			return Catalog{}, fmt.Errorf("layout %q: %w", l.ID, err)
		}
		if other, ok := serials[m.Serial]; ok {
			return Catalog{}, fmt.Errorf("layout %q: serial %q is also used by %q", l.ID, m.Serial, other)
		}
		serials[m.Serial] = l.ID
		l.SourceID = m.ID
		if err := expandLayout(&l, m); err != nil {
			return Catalog{}, fmt.Errorf("layout %q: %w", l.ID, err)
		}
		cat.Models = append(cat.Models, m)
		cat.Layouts = append(cat.Layouts, l)
	}
	if len(cat.Models) == 0 {
		return Catalog{}, fmt.Errorf("layouts: no devices enabled")
	}
	for _, l := range views {
		m, err := sourceModel(l.Source, cat.Models)
		if err != nil {
			if isHidden(l.Source, hidden) {
				continue
			}
			return Catalog{}, fmt.Errorf("layout %q: %w", l.ID, err)
		}
		l.SourceID = m.ID
		if err := expandLayout(&l, m); err != nil {
			return Catalog{}, fmt.Errorf("layout %q: %w", l.ID, err)
		}
		cat.Layouts = append(cat.Layouts, l)
	}
	return cat, nil
}

// isHidden reports whether a view's source selects a disabled device.
func isHidden(s LayoutSource, hidden []Layout) bool {
	for _, h := range hidden {
		if h.Source.VendorID == s.VendorID && h.Source.ProductID == s.ProductID && (s.ModelID == "" || s.ModelID == h.ID) {
			return true
		}
	}
	return false
}

// deviceModel derives a device's counts from the layout's elements and builds
// its model. index numbers the device for its default serial.
func deviceModel(l Layout, index int) (deck.Model, error) {
	d := l.Device
	spec := deck.Spec{
		ID: l.ID, Name: l.Name, VendorID: l.Source.VendorID, ProductID: l.Source.ProductID,
		Manufacturer: d.Manufacturer, Serial: d.Serial, FirmwareAP2: d.FirmwareAP2,
		Protocol: d.Protocol, Columns: d.Columns, KeySize: d.KeySize,
		Panel:   deck.Size{W: d.Panel.W, H: d.Panel.H},
		Rotated: d.Rotated, QuarterTurn: d.QuarterTurn, KnobPlacement: d.KnobPlacement,
		UnitInfoTail: d.UnitInfoTail,
	}
	if spec.Serial == "" {
		spec.Serial = fmt.Sprintf("EMU%011d", index)
	}
	var strip, screen bool
	for _, e := range l.Elements {
		count := 1
		if e.Count != nil {
			count = *e.Count
		}
		end := e.Index + count
		switch e.Type {
		case "key":
			spec.Keys = max(spec.Keys, end)
		case "dial":
			spec.Dials = max(spec.Dials, end)
		case "touchKey":
			spec.TouchKeys = max(spec.TouchKeys, end)
		case "strip":
			strip = true
		case "screen":
			screen = true
		}
	}
	if strip != (d.Strip != LayoutSize{}) {
		return deck.Model{}, fmt.Errorf("device.strip and a strip element must both be present or both absent")
	}
	if screen != (d.Screen != LayoutSize{}) {
		return deck.Model{}, fmt.Errorf("device.screen and a screen element must both be present or both absent")
	}
	spec.Strip = deck.Size{W: d.Strip.W, H: d.Strip.H}
	spec.Screen = deck.Size{W: d.Screen.W, H: d.Screen.H}
	return deck.NewModel(spec)
}

func sourceModel(source LayoutSource, models []deck.Model) (deck.Model, error) {
	var matches []deck.Model
	for _, m := range models {
		if m.VendorID == source.VendorID && m.ProductID == source.ProductID && (source.ModelID == "" || source.ModelID == m.ID) {
			matches = append(matches, m)
		}
	}
	if len(matches) != 1 {
		return deck.Model{}, fmt.Errorf("source %04x:%04x modelId %q resolves to %d devices; specify a known, unambiguous source", source.VendorID, source.ProductID, source.ModelID, len(matches))
	}
	return matches[0], nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func expandLayout(l *Layout, m deck.Model) error {
	if !finite(l.Width) || !finite(l.Height) || l.Width <= 0 || l.Height <= 0 || l.Width > 10000 || l.Height > 10000 {
		return fmt.Errorf("canvas dimensions must be positive and at most 10000")
	}
	counts := map[string]int{"key": m.Keys(), "dial": m.Dials, "touchKey": m.TouchKeys, "strip": 0, "screen": 0}
	if !m.Strip.Empty() {
		counts["strip"] = 1
	}
	if !m.Screen.Empty() {
		counts["screen"] = 1
	}
	seen := map[string]map[int]bool{}
	var elements []LayoutElement
	for _, e := range l.Elements {
		total, ok := counts[e.Type]
		if !ok {
			return fmt.Errorf("unknown element type %q", e.Type)
		}
		count := 1
		if e.Count != nil {
			count = *e.Count
		}
		cols := count
		if e.Columns != nil {
			cols = *e.Columns
		}
		if count < 1 || cols < 1 || cols > count || e.Index < 0 || count > total || e.Index > total-count {
			return fmt.Errorf("%s: invalid source indices/count/columns", e.Type)
		}
		if !finite(e.X) || !finite(e.Y) || !finite(e.Width) || !finite(e.Height) || !finite(e.GapX) || !finite(e.GapY) ||
			e.X < 0 || e.Y < 0 || e.Width <= 0 || e.Height <= 0 || e.GapX < 0 || e.GapY < 0 {
			return fmt.Errorf("%s: invalid geometry", e.Type)
		}
		if seen[e.Type] == nil {
			seen[e.Type] = map[int]bool{}
		}
		for i := range count {
			item := LayoutElement{
				Type: e.Type, Index: e.Index + i, Width: e.Width, Height: e.Height,
				X: e.X + float64(i%cols)*(e.Width+e.GapX),
				Y: e.Y + float64(i/cols)*(e.Height+e.GapY),
			}
			if item.X+item.Width > l.Width+1e-9 || item.Y+item.Height > l.Height+1e-9 {
				return fmt.Errorf("%s %d: outside canvas", item.Type, item.Index)
			}
			if seen[item.Type][item.Index] {
				return fmt.Errorf("%s %d: duplicate mapping", item.Type, item.Index)
			}
			for _, other := range elements {
				if item.X < other.X+other.Width-1e-9 && other.X < item.X+item.Width-1e-9 &&
					item.Y < other.Y+other.Height-1e-9 && other.Y < item.Y+item.Height-1e-9 {
					return fmt.Errorf("%s %d overlaps %s %d", item.Type, item.Index, other.Type, other.Index)
				}
			}
			seen[item.Type][item.Index] = true
			elements = append(elements, item)
		}
	}
	for typ, count := range counts {
		if len(seen[typ]) != count {
			return fmt.Errorf("%s: mapped %d of %d controls", typ, len(seen[typ]), count)
		}
	}
	l.Elements = elements
	return nil
}

// MergeLayouts lets an external file replace a bundled entry by ID, add new
// entries, or hide a bundled one with `enabled: false`. A disabled custom entry
// keeps the bundled entry's definition so its views can be hidden with it.
func MergeLayouts(base, custom []Layout) ([]Layout, error) {
	result := append([]Layout(nil), base...)
	for _, l := range custom {
		found := false
		for i := range result {
			if result[i].ID != l.ID {
				continue
			}
			found = true
			if l.disabled() {
				result[i].Enabled = l.Enabled
			} else {
				result[i] = l
			}
			break
		}
		if !found {
			if l.disabled() {
				return nil, fmt.Errorf("layout %q: cannot disable an unknown layout", l.ID)
			}
			result = append(result, l)
		}
	}
	return result, nil
}

package ui

import (
	"bytes"
	"fmt"
	"math"
	"strings"
	"testing"

	"stream-deck-plus-emulator/internal/deck"
)

const testLayout = `layouts:
  - id: custom-plus
    name: Custom Plus
    source: {vendorId: 0x0fd9, productId: 0x0084}
    width: 8
    height: 3
    elements:
      - {type: key, count: 8, columns: 8, x: 0, y: 0, width: 1, height: 1}
      - {type: strip, x: 0, y: 1, width: 8, height: 1}
      - {type: dial, count: 4, x: 0, y: 2, width: 1, height: 1}
`

func TestDefaultLayouts(t *testing.T) {
	cat, err := DefaultCatalog()
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]Layout{}
	for _, l := range cat.Layouts {
		byID[l.ID] = l
	}
	for _, m := range cat.Models {
		if l, ok := byID[m.ID]; !ok || l.SourceID != m.ID {
			t.Errorf("missing stock view of %s", m.ID)
		}
	}
	l := byID["plus-xl-studio"]
	if l.SourceID != "plus-xl" {
		t.Fatalf("source: %q", l.SourceID)
	}
	var keys, dials []LayoutElement
	var strip LayoutElement
	for _, e := range l.Elements {
		switch e.Type {
		case "key":
			keys = append(keys, e)
		case "dial":
			dials = append(dials, e)
		case "strip":
			strip = e
		}
	}
	if len(keys) != 36 || len(dials) != 6 {
		t.Fatalf("keys %d dials %d", len(keys), len(dials))
	}
	for i, key := range keys {
		wantX := 1.36 + float64(i%18)*1.30
		wantY := 0.2 + float64(i/18)*1.24
		if key.Index != i || math.Abs(key.X-wantX) > 1e-9 || math.Abs(key.Y-wantY) > 1e-9 || key.X < 1 || key.X >= strip.X+strip.Width {
			t.Errorf("key %d: %+v", i, key)
		}
	}
	if strip.Y != 2.58 {
		t.Errorf("strip y: %v, want 2.58", strip.Y)
	}
	if strip.Y <= keys[35].Y+keys[35].Height {
		t.Errorf("strip is not beneath both key rows")
	}
	for i, dial := range dials {
		if dial.Index != i || (i < 3 && dial.X >= strip.X) || (i >= 3 && dial.X <= strip.X+strip.Width) {
			t.Errorf("dial %d: %+v", i, dial)
		}
		if i%3 != 0 && dial.Y <= dials[i-1].Y {
			t.Errorf("dials not vertical: %+v", dials)
		}
	}
}

// resolveWithDefaults parses text, merges it over the bundled layouts and resolves.
func resolveWithDefaults(text string) (Catalog, error) {
	base, err := DefaultLayouts()
	if err != nil {
		return Catalog{}, err
	}
	custom, err := ParseLayouts(strings.NewReader(text))
	if err != nil {
		return Catalog{}, err
	}
	merged, err := MergeLayouts(base, custom)
	if err != nil {
		return Catalog{}, err
	}
	return Resolve(merged)
}

func TestParseLayouts(t *testing.T) {
	cat, err := resolveWithDefaults(testLayout)
	if err != nil {
		t.Fatal(err)
	}
	l := cat.Layouts[len(cat.Layouts)-1]
	if l.ID != "custom-plus" || l.SourceID != "plus" || len(l.Elements) != 13 || l.Elements[7].Index != 7 || l.Elements[7].X != 7 {
		t.Errorf("expanded layout: %+v", l)
	}
	for name, text := range map[string]string{
		"unknown field":      strings.Replace(testLayout, "width: 8", "widht: 8", 1),
		"unknown source":     strings.Replace(testLayout, "0x0084", "0xffff", 1),
		"ambiguous source":   strings.Replace(testLayout, "0x0084", "0x00b9", 1),
		"missing source":     strings.Replace(testLayout, "vendorId: 0x0fd9, ", "", 1),
		"invalid id":         strings.Replace(testLayout, "custom-plus", "../bad", 1),
		"empty name":         strings.Replace(testLayout, "name: Custom Plus", `name: ""`, 1),
		"missing control":    strings.Replace(testLayout, "count: 4", "count: 3", 1),
		"bad index":          strings.Replace(testLayout, "type: dial,", "type: dial, index: 4,", 1),
		"bad count":          strings.Replace(testLayout, "count: 4", "count: -1", 1),
		"zero count":         strings.Replace(testLayout, "count: 4", "count: 0", 1),
		"zero columns":       strings.Replace(testLayout, "columns: 8", "columns: 0", 1),
		"bad columns":        strings.Replace(testLayout, "columns: 8", "columns: -1", 1),
		"unknown element":    strings.Replace(testLayout, "type: strip", "type: screen", 1),
		"duplicate":          testLayout + "      - {type: dial, x: 6, y: 2, width: 1, height: 1}\n",
		"overlap":            strings.Replace(testLayout, "x: 0, y: 2", "x: 0, y: 1", 1),
		"outside":            strings.Replace(testLayout, "width: 8\n", "width: 7\n", 1),
		"non finite":         strings.Replace(testLayout, "width: 8\n", "width: .inf\n", 1),
		"negative gap":       strings.Replace(testLayout, "columns: 8,", "columns: 8, gapX: -1,", 1),
		"zero size":          strings.Replace(testLayout, "height: 3", "height: 0", 1),
		"duplicate id":       testLayout + strings.TrimPrefix(testLayout, "layouts:\n"),
		"multiple documents": testLayout + "---\n" + testLayout,
		"oversized":          testLayout + strings.Repeat(" ", 1<<20),
		"disable unknown":    "layouts:\n  - {id: nope, enabled: false}\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := resolveWithDefaults(text); err == nil {
				t.Fatal("invalid layout accepted")
			}
		})
	}
}

const customDevice = `layouts:
  - id: my-deck
    name: My Deck
    source: {vendorId: 0x0fd9, productId: 0xf123}
    device: {columns: 4, keySize: 64, panel: {w: 300, h: 200}, strip: {w: 256, h: 40}, rotated: true, unitInfoTail: [1, 2]}
    width: 4
    height: 4
    elements:
      - {type: key, count: 8, columns: 4, x: 0, y: 0, width: 1, height: 1}
      - {type: strip, x: 0, y: 2, width: 4, height: 1}
      - {type: dial, count: 2, x: 0, y: 3, width: 1, height: 1, gapX: 1}
`

func TestCustomDevice(t *testing.T) {
	cat, err := resolveWithDefaults(customDevice)
	if err != nil {
		t.Fatal(err)
	}
	m := cat.Models[len(cat.Models)-1]
	if m.ID != "my-deck" || m.Name != "My Deck" || m.ProductID != 0xf123 || m.VendorID != 0x0fd9 || m.Rows != 2 || m.Cols != 4 ||
		m.Dials != 2 || m.Strip != (deck.Size{W: 256, H: 40}) || !m.Rotated || m.KeySize != 64 {
		t.Errorf("model: %+v", m)
	}
	if want := []byte{2, 4, 64, 0, 64, 0, 44, 1, 200, 0, 1, 2}; !bytes.Equal(m.Features[0x08], want) {
		t.Errorf("unit info %v, want %v", m.Features[0x08], want)
	}
	if m.Serial != fmt.Sprintf("EMU%011d", len(cat.Models)) {
		t.Errorf("serial %q", m.Serial)
	}
	if l := cat.Layouts[len(cat.Models)-1]; l.ID != "my-deck" || l.SourceID != "my-deck" {
		t.Errorf("device layout: %+v", l)
	}
	for name, text := range map[string]string{
		"strip without size":    strings.Replace(customDevice, "strip: {w: 256, h: 40}, ", "", 1),
		"size without strip":    strings.Replace(customDevice, "{type: strip, x: 0, y: 2, width: 4, height: 1}", "{type: dial, index: 2, x: 0, y: 2, width: 1, height: 1}", 1),
		"columns do not divide": strings.Replace(customDevice, "columns: 4, keySize", "columns: 3, keySize", 1),
		"vendor needs maker":    strings.Replace(customDevice, "0x0fd9", "0x1234", 1),
		"bad knob placement":    strings.Replace(customDevice, "rotated: true", "knobPlacement: left", 1),
		"serial clash":          strings.Replace(customDevice, "device: {", "device: {serial: EMU00000000001, ", 1),
		"huge key size":         strings.Replace(customDevice, "keySize: 64", "keySize: 70000", 1),
		"unknown device field":  strings.Replace(customDevice, "rotated: true", "spinning: true", 1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := resolveWithDefaults(text); err == nil {
				t.Fatal("invalid device accepted")
			}
		})
	}
}

func TestDisabledDevices(t *testing.T) {
	cat, err := resolveWithDefaults("layouts:\n  - {id: plus-xl, enabled: false}\n  - {id: neo, enabled: false}\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range cat.Models {
		if m.ID == "plus-xl" || m.ID == "neo" {
			t.Errorf("%s still emulated", m.ID)
		}
	}
	for _, l := range cat.Layouts {
		if l.ID == "plus-xl" || l.ID == "plus-xl-studio" || l.ID == "neo" {
			t.Errorf("%s still listed", l.ID)
		}
	}
	// Disabling a view alone keeps its device.
	cat, err = resolveWithDefaults("layouts:\n  - {id: plus-xl-studio, enabled: false}\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Models) != len(defaultModels(t)) || len(cat.Layouts) != len(cat.Models) {
		t.Errorf("%d models, %d layouts", len(cat.Models), len(cat.Layouts))
	}
	every := "layouts:\n"
	for _, m := range defaultModels(t) {
		every += "  - {id: " + m.ID + ", enabled: false}\n"
	}
	if _, err := resolveWithDefaults(every); err == nil {
		t.Error("no enabled devices accepted")
	}
}

func TestBundledDeviceIdentity(t *testing.T) {
	byID := map[string]deck.Model{}
	models := defaultModels(t)
	for _, m := range models {
		byID[m.ID] = m
	}
	previous := []string{
		"plus", "neo", "mk2", "xl", "plus-xl", "module-15", "module-15-vert",
		"module-6", "module-6-vert", "module-32", "module-32-vert", "studio",
		"pedal", "galleon-100",
	}
	if len(models) < len(previous) {
		t.Fatalf("got %d bundled devices, want at least %d", len(models), len(previous))
	}
	for i, id := range previous {
		m := models[i]
		if m.ID != id || m.Serial != fmt.Sprintf("EMU%011d", i+1) {
			t.Errorf("bus position %d: %s (%s), want %s (EMU%011d)", i+1, m.ID, m.Serial, id, i+1)
		}
	}
	plus := byID["plus"]
	if want := []byte{2, 4, 120, 0, 120, 0, 0x20, 3, 0xe0, 1, 4, 5, 1, 4, 4}; !bytes.Equal(plus.Features[0x08], want) {
		t.Errorf("plus unit info %v", plus.Features[0x08])
	}
	if plus.Serial != "EMU00000000001" || plus.Dials != 4 || plus.Strip != (deck.Size{W: 800, H: 100}) {
		t.Errorf("plus: %+v", plus)
	}
	g := byID["galleon-100"]
	if g.VendorID != 0x1b1c || g.Manufacturer != "Corsair" || g.FirmwareAP2 != "3.06.006" || g.KnobPlacement != "above" || g.Rows != 4 || g.Cols != 3 {
		t.Errorf("galleon: %+v", g)
	}
	if m := byID["module-15-vert"]; m.ProductID != 0x00b9 || m.Rows != 5 || m.Cols != 3 {
		t.Errorf("module-15-vert: %+v", m)
	}
	if m := byID["pedal"]; m.Keys() != 3 || m.KeySize != 0 {
		t.Errorf("pedal: %+v", m)
	}
}

func TestMergeLayouts(t *testing.T) {
	base, err := DefaultLayouts()
	if err != nil {
		t.Fatal(err)
	}
	custom, err := ParseLayouts(strings.NewReader(testLayout))
	if err != nil {
		t.Fatal(err)
	}
	replacement := custom[0]
	replacement.ID = "plus"
	got, err := MergeLayouts(base, []Layout{replacement, custom[0]})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(base)+1 || got[len(got)-1].ID != "custom-plus" {
		t.Fatalf("merge changed base or lost layouts: %v", got)
	}
	for i, original := range base {
		if original.ID == "plus" {
			if original.Name == "Custom Plus" || got[i].ID != "plus" || got[i].Name != "Custom Plus" {
				t.Errorf("replacement changed base or position: original %+v, merged %+v", original, got[i])
			}
		} else if got[i].ID != original.ID || got[i].Name != original.Name {
			t.Errorf("unrelated layout changed at %d: %+v", i, got[i])
		}
	}
}

func TestLayoutAPIAndSharedDevice(t *testing.T) {
	r := newRig([]string{testHost})
	rec := r.do("GET", "/api/layouts", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"sourceId":"plus-xl"`) || !strings.Contains(rec.Body.String(), `"id":"plus-xl-studio"`) {
		t.Fatalf("layout API: %d %s", rec.Code, rec.Body)
	}
	if rec := r.do("GET", "/kiosk/plus-xl-studio", ""); rec.Code != 200 {
		t.Errorf("custom kiosk: %d", rec.Code)
	}
	// The layout is a view, not an extra USB device/API identity.
	if rec := r.do("POST", "/api/devices/plus-xl-studio/connect", ""); rec.Code != 404 {
		t.Errorf("layout unexpectedly created a device: %d", rec.Code)
	}
	for _, action := range []string{"connect", "disconnect"} {
		if rec := r.do("POST", fmt.Sprintf("/api/devices/plus-xl/%s", action), ""); rec.Code != 204 {
			t.Errorf("source %s: %d", action, rec.Code)
		}
	}
	if strings.Join(r.linker.calls, ",") != "connect plus-xl,disconnect plus-xl" {
		t.Errorf("source connection: %v", r.linker.calls)
	}
}

func TestProtocolV1(t *testing.T) {
	byID := map[string]deck.Model{}
	for _, m := range defaultModels(t) {
		byID[m.ID] = m
	}
	for id, tc := range map[string]struct {
		productID  uint16
		rows, cols int
	}{
		"module-6":      {0x00b8, 2, 3},
		"module-6-vert": {0x00b8, 3, 2},
		"mini":          {0x0063, 2, 3},
		"mini-2022":     {0x0090, 2, 3},
		"mini-discord":  {0x00b3, 2, 3},
	} {
		m, ok := byID[id]
		if !ok || m.Protocol != "v1" || m.ProductID != tc.productID || m.Rows != tc.rows || m.Cols != tc.cols || m.KeySize != 80 || m.Features != nil {
			t.Errorf("%s: %+v", id, m)
		}
	}
	for name, text := range map[string]string{
		"v1 with dials":    strings.Replace(customDevice, "columns: 4,", "protocol: v1, columns: 4,", 1),
		"unknown protocol": strings.Replace(customDevice, "columns: 4,", "protocol: v3, columns: 4,", 1),
	} {
		if _, err := resolveWithDefaults(text); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := resolveWithDefaults(strings.Replace(customDevice, "columns: 4,", "protocol: v2, columns: 4,", 1)); err != nil {
		t.Errorf("v2 rejected: %v", err)
	}
	mini := `layouts:
  - id: my-mini
    name: My Mini
    source: {vendorId: 0x0fd9, productId: 0x0063}
    device: {protocol: v1, columns: 3, keySize: 80}
    width: 3
    height: 2
    elements:
      - {type: key, count: 6, columns: 3, x: 0, y: 0, width: 1, height: 1}
`
	if cat, err := resolveWithDefaults(mini); err != nil || cat.Models[len(cat.Models)-1].Protocol != "v1" {
		t.Errorf("custom mini: %v", err)
	}
}

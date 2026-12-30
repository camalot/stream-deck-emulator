package deck

import (
	"encoding/binary"
	"fmt"
	"math"
)

// Size is a display size in pixels. The zero Size means the display is absent.
type Size struct {
	W int `json:"w"`
	H int `json:"h"`
}

func (s Size) Empty() bool { return s.W == 0 || s.H == 0 }

// Model describes one Stream Deck variant. Everything a Device does that
// differs between variants is derived from it.
type Model struct {
	ID   string
	Name string // USB product string
	// Protocol is "v1" for the Mini family; empty or "v2" for everything else.
	Protocol  string
	ProductID uint16
	Serial    string
	// Zero values retain the Elgato identity used by existing models.
	VendorID     uint16
	Manufacturer string
	FirmwareAP2  string // empty retains the default application firmware version

	Rows, Cols int
	KeySize    int // key image edge in pixels
	// Rotated reports that the host sends key and screen images rotated by
	// 180 degrees because the panel is mounted upside down.
	Rotated bool
	// QuarterTurn reports key and strip-region images sent 90 degrees
	// counter-clockwise. Strip coordinates remain in display orientation.
	QuarterTurn bool

	Dials         int
	KnobPlacement string // empty means below; "above" puts dials and strip above keys
	Strip         Size   // touch strip
	Screen        Size   // info screen
	TouchKeys     int    // sensor keys, reported after the regular keys

	// Features holds the payloads of the static feature reports by report id.
	Features map[byte][]byte
}

func (m Model) Keys() int { return m.Rows * m.Cols }

func (m Model) usbVendorID() uint16 {
	if m.VendorID != 0 {
		return m.VendorID
	}
	return vendorID
}

func (m Model) usbManufacturer() string {
	if m.Manufacturer != "" {
		return m.Manufacturer
	}
	return manufacturer
}

// unitInfo builds the payload of featureUnitInfo: rows, columns, key width,
// key height, panel width, panel height, then a tail of unknown meaning.
func unitInfo(rows, cols, keySize, panelW, panelH int, tail ...byte) []byte {
	info := []byte{clampUint8(rows), clampUint8(cols)}
	for _, v := range []int{keySize, keySize, panelW, panelH} {
		info = binary.LittleEndian.AppendUint16(info, clampUint16(v))
	}
	return append(info, tail...)
}

// features returns the static feature reports of a model. Only the unit
// info differs between models; the rest is replayed from a real device.
func features(unit []byte) map[byte][]byte {
	return map[byte][]byte{
		featureUnitInfo:  unit,
		featureUnknown09: {0x01, 0x00, 0x01, 0x00, 0xd3, 0x29},
		featureUnknown0a: {0x04},
		featureUnknown0b: {0x02, byte(bcdDevice & 0xff), byte(bcdDevice >> 8)},
		featureUnknown0c: {0x08},
	}
}

// Spec is a device definition from configuration. Rows follow from Keys and
// Columns. Panel defaults to the key grid at KeySize.
type Spec struct {
	ID        string
	Name      string
	VendorID  uint16
	ProductID uint16
	// Manufacturer is required for a vendor other than Elgato's.
	Manufacturer string
	Serial       string
	FirmwareAP2  string

	// Protocol is "v2" (the default) or "v1", the Mini family's older protocol,
	// which is not emulated yet.
	Protocol string

	Keys, Columns, Dials, TouchKeys int
	KeySize                         int
	Panel, Strip, Screen            Size
	Rotated, QuarterTurn            bool
	KnobPlacement                   string
	// UnitInfoTail is the unit info report's trailing bytes of unknown meaning.
	UnitInfoTail []byte
}

// NewModel validates a Spec and builds the Model it describes.
func NewModel(s Spec) (Model, error) {
	switch {
	case s.ID == "" || s.Name == "":
		return Model{}, fmt.Errorf("device needs an id and a name")
	case s.Protocol != "" && s.Protocol != "v1" && s.Protocol != "v2":
		return Model{}, fmt.Errorf("protocol must be v1 or v2")
	case s.ProductID == 0 || s.VendorID == 0:
		return Model{}, fmt.Errorf("device needs a vendor and product id")
	case s.Keys < 0 || s.Dials < 0 || s.TouchKeys < 0 || s.Dials > 255 || s.TouchKeys > 255:
		return Model{}, fmt.Errorf("invalid control counts")
	case s.Keys == 0 && s.Columns != 0, s.Keys > 0 && (s.Columns < 1 || s.Keys%s.Columns != 0):
		return Model{}, fmt.Errorf("columns %d must evenly divide %d keys", s.Columns, s.Keys)
	case s.Keys/max(s.Columns, 1) > 255 || s.Columns > 255:
		return Model{}, fmt.Errorf("key grid is too large")
	case s.KeySize < 0 || s.KeySize > math.MaxUint16 || (s.Keys > 0 && s.KeySize == 0 && !s.Panel.Empty()):
		return Model{}, fmt.Errorf("invalid key size")
	case s.KnobPlacement != "" && s.KnobPlacement != "below" && s.KnobPlacement != "above":
		return Model{}, fmt.Errorf("knobPlacement must be below or above")
	case s.VendorID != vendorID && s.Manufacturer == "":
		return Model{}, fmt.Errorf("manufacturer is required for vendor %#04x", s.VendorID)
	}
	for _, size := range []Size{s.Panel, s.Strip, s.Screen} {
		if size.W < 0 || size.H < 0 || size.W > math.MaxUint16 || size.H > math.MaxUint16 {
			return Model{}, fmt.Errorf("invalid display size")
		}
	}
	if s.Protocol == "v1" {
		return newV1Model(s)
	}
	rows := 0
	if s.Keys > 0 {
		rows = s.Keys / s.Columns
	}
	panel := s.Panel
	if panel.Empty() {
		panel = Size{W: s.Columns * s.KeySize, H: rows * s.KeySize}
	}
	return Model{
		ID: s.ID, Name: s.Name, VendorID: s.VendorID, ProductID: s.ProductID,
		Manufacturer: s.Manufacturer, Serial: s.Serial, FirmwareAP2: s.FirmwareAP2,
		Rows: rows, Cols: s.Columns, KeySize: s.KeySize,
		Rotated: s.Rotated, QuarterTurn: s.QuarterTurn,
		Dials: s.Dials, KnobPlacement: s.KnobPlacement,
		Strip: s.Strip, Screen: s.Screen, TouchKeys: s.TouchKeys,
		Features: features(unitInfo(rows, s.Columns, s.KeySize, panel.W, panel.H, s.UnitInfoTail...)),
	}, nil
}

// clampUint8 converts a size or count to uint8, saturating at the maximum.
func clampUint8(n int) uint8 {
	return uint8(min(max(n, 0), math.MaxUint8))
}

// clampUint16 converts a size or count to uint16, saturating at the maximum.
func clampUint16(n int) uint16 {
	return uint16(min(max(n, 0), math.MaxUint16))
}

// newV1Model builds a Mini family model: keys only, with BMP key images of
// KeySize pixels and no unit info report.
func newV1Model(s Spec) (Model, error) {
	switch {
	case s.Keys < 1 || s.Keys > v1MaxKeys || s.KeySize < 1:
		return Model{}, fmt.Errorf("protocol v1 needs 1 to %d keys and a key size", v1MaxKeys)
	case s.Dials != 0 || s.TouchKeys != 0 || !s.Strip.Empty() || !s.Screen.Empty() || !s.Panel.Empty() || s.QuarterTurn || s.Rotated || s.KnobPlacement != "":
		return Model{}, fmt.Errorf("protocol v1 devices have only keys, shown upright")
	}
	return Model{
		ID: s.ID, Name: s.Name, Protocol: "v1", VendorID: s.VendorID, ProductID: s.ProductID,
		Manufacturer: s.Manufacturer, Serial: s.Serial, FirmwareAP2: s.FirmwareAP2,
		Rows: s.Keys / s.Columns, Cols: s.Columns, KeySize: s.KeySize,
	}, nil
}

package deck

// Fixture models for tests. Production models come from the layouts YAML via NewModel.

var Plus = Model{
	ID:        "plus",
	Name:      "Stream Deck +",
	ProductID: 0x0084,
	Serial:    "EMU00000000001",
	Rows:      2,
	Cols:      4,
	KeySize:   120,
	Dials:     4,
	Strip:     Size{W: 800, H: 100},
	Features:  features(unitInfo(2, 4, 120, 800, 480, 0x04, 0x05, 0x01, 0x04, 0x04)),
}

// Neo has no reference dump: the panel size in its unit info is a guess.
var Neo = Model{
	ID:        "neo",
	Name:      "Stream Deck Neo",
	ProductID: 0x009a,
	Serial:    "EMU00000000002",
	Rows:      2,
	Cols:      4,
	KeySize:   96,
	Rotated:   true,
	Screen:    Size{W: 248, H: 58},
	TouchKeys: 2,
	Features:  features(unitInfo(2, 4, 96, 480, 320)),
}

var MK2 = Model{
	ID:        "mk2",
	Name:      "Stream Deck MK.2",
	ProductID: 0x0080,
	Serial:    "EMU00000000003",
	Rows:      3,
	Cols:      5,
	KeySize:   72,
	Rotated:   true,
	Features:  features(unitInfo(3, 5, 72, 480, 272)),
}

// The models below have no reference dump. Product ids marked "placeholder"
// do not belong to a real Elgato product; the others, key sizes, rotation and
// panel sizes come from open-source protocol descriptions and are unverified.

var XL = Model{
	ID:        "xl",
	Name:      "Stream Deck XL",
	ProductID: 0x006c,
	Serial:    "EMU00000000004",
	Rows:      4,
	Cols:      8,
	KeySize:   96,
	Rotated:   true,
	Features:  features(unitInfo(4, 8, 96, 1024, 600)),
}

// PlusXL has the Plus's dials and touch strip over a 9x4 key grid and six
// dials, each of which also presses.
var PlusXL = Model{
	ID:          "plus-xl",
	Name:        "Stream Deck + XL",
	ProductID:   0x00c6,
	Serial:      "EMU00000000005",
	Rows:        4,
	Cols:        9,
	KeySize:     120,
	Dials:       6,
	QuarterTurn: true,
	Strip:       Size{W: 1200, H: 100},
	Features:    features(unitInfo(4, 9, 120, 1200, 760, 0x04, 0x05, 0x01, 0x04, 0x04)),
}

// Module15 is the 15 key module, which behaves like the MK.2.
var Module15 = Model{
	ID:        "module-15",
	Name:      "Stream Deck Module (15 Keys)",
	ProductID: 0x00b9,
	Serial:    "EMU00000000006",
	Rows:      3,
	Cols:      5,
	KeySize:   72,
	Rotated:   true,
	Features:  features(unitInfo(3, 5, 72, 480, 272)),
}

// Module15Vert is the 15 key module mounted upright.
var Module15Vert = Model{
	ID:        "module-15-vert",
	Name:      "Stream Deck Module (15 Keys) Vertical",
	ProductID: 0x00b9, // same as Module15
	Serial:    "EMU00000000007",
	Rows:      5,
	Cols:      3,
	KeySize:   72,
	Rotated:   true,
	Features:  features(unitInfo(5, 3, 72, 272, 480)),
}

// Module6 and Module32 follow the 15 key module's behavior. Their key and
// panel sizes are unverified.
// Mini6 is a Mini family module: protocol v1, keys only.
var Mini6 = Model{
	ID:        "mini-6",
	Name:      "Stream Deck Module (6 Keys)",
	Protocol:  "v1",
	ProductID: 0x00b8,
	Serial:    "EMU00000000013",
	Rows:      2,
	Cols:      3,
	KeySize:   80,
}

var Module32 = Model{
	ID:        "module-32",
	Name:      "Stream Deck Module (32 Keys)",
	ProductID: 0x00ba,
	Serial:    "EMU00000000015",
	Rows:      4,
	Cols:      8,
	KeySize:   96,
	Rotated:   true,
	Features:  features(unitInfo(4, 8, 96, 1024, 600)),
}

var Module32Vert = Model{
	ID:        "module-32-vert",
	Name:      "Stream Deck Module (32 Keys) Vertical",
	ProductID: 0x00ba, // same as Module32
	Serial:    "EMU00000000016",
	Rows:      8,
	Cols:      4,
	KeySize:   96,
	Rotated:   true,
	Features:  features(unitInfo(8, 4, 96, 600, 1024)),
}

var Studio = Model{
	ID:        "studio",
	Name:      "Stream Deck Studio",
	ProductID: 0x00aa,
	Serial:    "EMU00000000008",
	Rows:      2,
	Cols:      16,
	KeySize:   144,
	Dials:     2,
	Features:  features(unitInfo(2, 16, 144, 2304, 288)),
}

// Pedal has three keys and no displays: images sent to it are ignored.
var Pedal = Model{
	ID:        "pedal",
	Name:      "Stream Deck Pedal",
	ProductID: 0x0086,
	Serial:    "EMU00000000011",
	Rows:      1,
	Cols:      3,
	Features:  features(unitInfo(1, 3, 0, 0, 0)),
}

// Galleon100 is experimental: identity and dimensions follow the shared
// streamdeck-layouts.yml catalogue, but HID reports have no hardware capture.
var Galleon100 = Model{
	ID:           "galleon-100",
	Name:         "Corsair Galleon 100",
	VendorID:     0x1b1c,
	Manufacturer: "Corsair",
	ProductID:    0x2b18,
	Serial:       "EMU00000000012",
	// Version metadata from Stream Deck's bundled Corsair K100 MK2 firmware.
	FirmwareAP2:   "3.06.006",
	Rows:          4,
	Cols:          3,
	KeySize:       120,
	Dials:         2,
	KnobPlacement: "above",
	Strip:         Size{W: 720, H: 384},
	Features:      features(unitInfo(4, 3, 120, 720, 864, 0x04, 0x05, 0x01, 0x04, 0x04)),
}

// Models lists the fixture variants in bus order.
func Models() []Model {
	return []Model{Plus, Neo, MK2, XL, PlusXL, Module15, Module15Vert, Module32, Module32Vert, Studio, Pedal, Galleon100}
}

func ModelByID(id string) (Model, bool) {
	for _, m := range Models() {
		if m.ID == id {
			return m, true
		}
	}
	return Model{}, false
}

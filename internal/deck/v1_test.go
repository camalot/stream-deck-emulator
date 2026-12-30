package deck

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	"stream-deck-plus-emulator/internal/usbip"
)

// quadrantImage is upright: red top left, green top right, blue bottom left,
// white bottom right.
func quadrantImage(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			c := color.NRGBA{A: 255}
			switch {
			case x < size/2 && y < size/2:
				c.R = 255
			case x >= size/2 && y < size/2:
				c.G = 255
			case x < size/2:
				c.B = 255
			default:
				c.R, c.G, c.B = 255, 255, 255
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// sentBMP is what a host sends: the image turned 90 degrees clockwise, as a
// bottom-up 24 bit BMP, which reads back as the transposed image.
func sentBMP(img *image.NRGBA) []byte {
	size := img.Bounds().Dx()
	stride := (size*3 + 3) &^ 3
	b := make([]byte, bmpHeader+stride*size)
	copy(b, "BM")
	le := binary.LittleEndian
	le.PutUint32(b[offBMPSize:], uint32(len(b)))
	le.PutUint32(b[offBMPData:], bmpHeader)
	le.PutUint32(b[14:], 40)
	le.PutUint32(b[offBMPW:], uint32(size))
	le.PutUint32(b[offBMPH:], uint32(size))
	le.PutUint16(b[26:], 1)
	le.PutUint16(b[offBMPBits:], 24)
	for sy := range size {
		for sx := range size {
			// sent(x, y) is upright(y, x).
			c := img.NRGBAAt(sy, sx)
			row := size - 1 - sy
			o := bmpHeader + row*stride + sx*3
			b[o], b[o+1], b[o+2] = c.B, c.G, c.R
		}
	}
	return b
}

func v1Chunk(key int, index byte, last bool, payload []byte) []byte {
	r := make([]byte, v1OutputReportSize)
	r[0], r[1], r[v1OffChunkIndex], r[v1OffChunkShow], r[v1OffChunkKey] = reportIDOutput, v1OutKeyImage, index, boolByte(last), byte(key+1)
	copy(r[v1ChunkHeader:], payload)
	return r
}

// sendKeyImage uploads bmp in chunks numbered from first.
func sendKeyImage(d *Device, key int, bmp []byte, first byte, flagLast bool) {
	const per = v1OutputReportSize - v1ChunkHeader
	for i := 0; i*per < len(bmp); i++ {
		end := min((i+1)*per, len(bmp))
		d.Out(0, v1Chunk(key, first+byte(i), flagLast && end == len(bmp), bmp[i*per:end]))
	}
}

func near(c color.Color, r, g, b uint8) bool {
	cr, cg, cb, _ := c.RGBA()
	diff := func(got uint32, want uint8) bool {
		d := int(got>>8) - int(want)
		return d > -24 && d < 24
	}
	return diff(cr, r) && diff(cg, g) && diff(cb, b)
}

func checkQuadrants(t *testing.T, jpg []byte, size int) {
	t.Helper()
	if jpg == nil {
		t.Fatal("no key image")
	}
	img, err := jpeg.Decode(bytes.NewReader(jpg))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != size || b.Dy() != size {
		t.Fatalf("size %v", b)
	}
	q := size / 4
	for _, p := range []struct {
		x, y    int
		r, g, b uint8
	}{{q, q, 255, 0, 0}, {3 * q, q, 0, 255, 0}, {q, 3 * q, 0, 0, 255}, {3 * q, 3 * q, 255, 255, 255}} {
		if !near(img.At(p.x, p.y), p.r, p.g, p.b) {
			t.Errorf("pixel %d,%d is %v, want %d,%d,%d", p.x, p.y, img.At(p.x, p.y), p.r, p.g, p.b)
		}
	}
}

func TestV1KeyImage(t *testing.T) {
	bmp := sentBMP(quadrantImage(80))
	for name, tc := range map[string]struct {
		first byte
		flag  bool
	}{
		"numbered from 1 with last flag": {1, true},
		"numbered from 0 with last flag": {0, true},
		"completed by BMP length":        {1, false},
	} {
		t.Run(name, func(t *testing.T) {
			d := attached(Mini6)
			events, cancel := d.Subscribe()
			defer cancel()
			sendKeyImage(d, 4, bmp, tc.first, tc.flag)
			checkQuadrants(t, d.KeyImage(4), 80)
			if e := <-events; e.Kind != EventKey || e.Index != 4 {
				t.Errorf("event %+v", e)
			}
			if d.KeyImage(3) != nil {
				t.Error("another key changed")
			}
		})
	}
}

func TestV1KeyImageRejected(t *testing.T) {
	good := sentBMP(quadrantImage(80))
	wrongSize := sentBMP(quadrantImage(72))
	notBMP := append([]byte("XX"), good[2:]...)
	d := attached(Mini6)
	sendKeyImage(d, 0, wrongSize, 1, true)
	sendKeyImage(d, 1, notBMP, 1, true)
	d.Out(0, v1Chunk(6, 1, true, good[:100])) // no such key
	zero := v1Chunk(0, 1, true, good[:100])
	zero[v1OffChunkKey] = 0 // keys count from 1
	d.Out(0, zero)
	// Chunk 3 without 1 and 2 is out of order and dropped.
	d.Out(0, v1Chunk(2, 3, true, good[:100]))
	// A gap abandons the image: chunk 1, then 3.
	d.Out(0, v1Chunk(3, 1, false, good[:1008]))
	d.Out(0, v1Chunk(3, 3, true, good[2016:3024]))
	d.Out(0, []byte{reportIDOutput, 0x07})
	for i := range 6 {
		if d.KeyImage(i) != nil {
			t.Errorf("key %d accepted a bad image", i)
		}
	}
	// A good image after the failures still works.
	sendKeyImage(d, 3, good, 1, true)
	checkQuadrants(t, d.KeyImage(3), 80)
}

func TestV1BMPSignedDimensions(t *testing.T) {
	d := attached(Mini6)
	want := quadrantImage(80)
	bmp := sentBMP(want)
	stride := (80*3 + 3) &^ 3
	for y := 0; y < 40; y++ {
		top := bmp[bmpHeader+y*stride : bmpHeader+(y+1)*stride]
		bottom := bmp[bmpHeader+(79-y)*stride : bmpHeader+(80-y)*stride]
		for i := range top {
			top[i], bottom[i] = bottom[i], top[i]
		}
	}
	binary.LittleEndian.PutUint32(bmp[offBMPH:], 0xffffffb0)
	got, err := d.decodeBMP(bmp)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []image.Point{{X: 20, Y: 20}, {X: 60, Y: 20}, {X: 20, Y: 60}, {X: 60, Y: 60}} {
		if got.At(p.X, p.Y) != want.At(p.X, p.Y) {
			t.Errorf("pixel %v = %v, want %v", p, got.At(p.X, p.Y), want.At(p.X, p.Y))
		}
	}
	for _, tc := range []struct {
		name   string
		offset int
		value  uint32
	}{
		{"negative width", offBMPW, 0xffffffb0},
		{"minimum height", offBMPH, 0x80000000},
		{"maximum height", offBMPH, 0x7fffffff},
	} {
		t.Run(tc.name, func(t *testing.T) {
			invalid := bytes.Clone(bmp)
			binary.LittleEndian.PutUint32(invalid[tc.offset:], tc.value)
			if _, err := d.decodeBMP(invalid); err == nil {
				t.Fatal("invalid dimensions accepted")
			}
		})
	}
}

func TestV1BMPRejectsOversizedImage(t *testing.T) {
	d := New(Model{KeySize: 65535})
	bmp := make([]byte, bmpHeader)
	copy(bmp, "BM")
	binary.LittleEndian.PutUint32(bmp[offBMPW:], 65535)
	binary.LittleEndian.PutUint32(bmp[offBMPH:], 65535)
	binary.LittleEndian.PutUint32(bmp[offBMPData:], bmpHeader)
	binary.LittleEndian.PutUint16(bmp[offBMPBits:], 24)
	if _, err := d.decodeBMP(bmp); err == nil {
		t.Fatal("truncated oversized BMP accepted")
	}
}

func TestV1Input(t *testing.T) {
	d := attached(Mini6)
	if err := d.SetKey(1, true); err != nil {
		t.Fatal(err)
	}
	if err := d.SetKey(5, true); err != nil {
		t.Fatal(err)
	}
	<-d.In()
	r := <-d.In()
	if len(r) != 65 || r[0] != 0x01 || !bytes.Equal(r[1:7], []byte{0, 1, 0, 0, 0, 1}) || !bytes.Equal(r[7:], make([]byte, 58)) {
		t.Errorf("input report %x", r)
	}
	for _, err := range []error{d.SetKey(6, true), d.PressDial(0, true), d.RotateDial(0, 1), d.Touch(TouchShort, 0, 0, 0, 0)} {
		if !errors.Is(err, ErrInput) {
			t.Errorf("unavailable input: %v", err)
		}
	}
}

func getFeature(d *Device, id byte) []byte {
	r, err := d.Control(usbip.Setup{RequestType: reqTypeHIDIn, Request: hidGetReport, Value: reportTypeFeature<<8 | uint16(id), Length: 32}, nil)
	if err != nil {
		return nil
	}
	return r
}

func setFeature(d *Device, data ...byte) {
	report := make([]byte, 32)
	copy(report, data)
	if _, err := d.Control(usbip.Setup{RequestType: reqTypeHIDOut, Request: hidSetReport, Value: reportTypeFeature<<8 | uint16(data[0])}, report); err != nil {
		panic(err)
	}
}

func TestV1Features(t *testing.T) {
	d := attached(Mini6)
	for id, want := range map[byte]string{0xa0: firmwareLD, 0xa1: firmwareAP2, 0xa2: firmwareAP1, 0x03: Mini6.Serial} {
		r := getFeature(d, id)
		if len(r) != 32 || r[0] != id || !bytes.Equal(r[1:5], []byte{0, 0, 0, 0}) {
			t.Errorf("feature %#02x header: %x", id, r)
			continue
		}
		text := r[5:]
		if id != 0x03 {
			text = r[5:17]
		}
		if got := string(bytes.TrimRight(text, "\x00")); got != want {
			t.Errorf("feature %#02x: %q, want %q", id, got, want)
		}
	}
	for _, id := range []byte{0x04, 0x06, 0x08, 0xa4} {
		if getFeature(d, id) != nil {
			t.Errorf("v2 feature %#02x answered", id)
		}
	}

	events, cancel := d.Subscribe()
	defer cancel()
	setFeature(d, 0x05, 0x55, 0xaa, 0xd1, 0x01, 40)
	if e := <-events; e.Kind != EventBrightness || e.Value != 40 || d.Brightness() != 40 {
		t.Errorf("brightness %+v / %d", e, d.Brightness())
	}
	setFeature(d, 0x05, 0x55, 0xaa, 0xd1, 0x02, 90) // wrong magic
	setFeature(d, 0x05, 0x55, 0xaa, 0xd1, 0x01, 250)
	if d.Brightness() != 100 {
		t.Errorf("brightness %d, want it clamped to 100", d.Brightness())
	}

	if r := getFeature(d, 0xa3); binary.LittleEndian.Uint32(r[2:]) != 0 || r[1] != 4 {
		t.Errorf("default sleep %x", r)
	}
	setFeature(d, 0x0b, 0xa2, 0x2c, 0x01, 0, 0) // 300 seconds
	if r := getFeature(d, 0xa3); r[0] != 0xa3 || r[1] != 4 || binary.LittleEndian.Uint32(r[2:]) != 300 {
		t.Errorf("sleep %x", r)
	}
}

func TestV1SleepBitPatterns(t *testing.T) {
	d := attached(Mini6)
	for _, value := range []uint32{0, 300, 0x7fffffff, 0x80000000, 0xffffffff} {
		report := make([]byte, v1FeatureReportSize)
		report[0], report[1] = v1FeatureCommand, v1CmdSleep
		binary.LittleEndian.PutUint32(report[v1OffSleep:], value)
		setFeature(d, report...)
		got := getFeature(d, v1FeatureSleepGet)
		if got[1] != 4 || binary.LittleEndian.Uint32(got[v1OffSleepValue:]) != value {
			t.Errorf("sleep %#x returned %x", value, got)
		}
	}
}

func TestV1ShowLogoBlanksKeys(t *testing.T) {
	d := attached(Mini6)
	sendKeyImage(d, 0, sentBMP(quadrantImage(80)), 1, true)
	if d.KeyImage(0) == nil {
		t.Fatal("image not stored")
	}
	events, cancel := d.Subscribe()
	defer cancel()
	setFeature(d, 0x0b, 0x63, 0x00)
	if d.KeyImage(0) != nil {
		t.Error("logo left the key image")
	}
	if e := <-events; e.Kind != EventReset {
		t.Errorf("event %+v", e)
	}
}

func TestV1Descriptors(t *testing.T) {
	d := New(Mini6)
	desc := func(requestType, kind byte) []byte {
		out, err := d.Control(usbip.Setup{RequestType: requestType, Request: reqGetDescriptor, Value: uint16(kind) << 8, Length: 1024}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	report := desc(reqTypeInterfaceIn, descReport)
	if bytes.Equal(report, reportDescriptor) || !bytes.Equal(report, reportDescriptorV1) {
		t.Error("v1 model served the v2 report descriptor")
	}
	// Input 65, output 1024 and the seven feature reports, each declared once.
	count := func(tag byte) (n int) {
		for i := 0; i+1 < len(report); i++ {
			if report[i] == itemReportID && (report[i+2] == tag) {
				n++
			}
		}
		return
	}
	if count(itemInput) != 1 || count(itemOutput) != 1 || count(itemFeature) != len(v1FeatureIDs) {
		t.Errorf("declared reports: %d input %d output %d feature", count(itemInput), count(itemOutput), count(itemFeature))
	}
	cfg := desc(reqTypeDeviceIn, descConfiguration)
	if !bytes.Contains(cfg, []byte{lenEndpointDesc, descEndpoint, endpointIn, transferInterrupt, 65, 0}) ||
		!bytes.Contains(cfg, []byte{lenEndpointDesc, descEndpoint, endpointOut, transferInterrupt, 0, 4}) {
		t.Errorf("endpoints: %x", cfg)
	}
	if hid := desc(reqTypeInterfaceIn, descHID); binary.LittleEndian.Uint16(hid[7:]) != uint16(len(reportDescriptorV1)) {
		t.Errorf("HID descriptor %x", hid)
	}
	if !bytes.Equal(New(MK2).model.reportDesc(), reportDescriptor) {
		t.Error("v2 model lost its descriptor")
	}
}

func TestNewModelV1(t *testing.T) {
	spec := Spec{ID: "mini", Name: "Mini", Protocol: "v1", VendorID: 0x0fd9, ProductID: 0x0063, Keys: 6, Columns: 3, KeySize: 80}
	m, err := NewModel(spec)
	if err != nil || !m.v1() || m.Rows != 2 || m.Cols != 3 || m.Features != nil || m.KeySize != 80 {
		t.Fatalf("%+v, %v", m, err)
	}
	for name, mutate := range map[string]func(*Spec){
		"dials":       func(s *Spec) { s.Dials = 1 },
		"strip":       func(s *Spec) { s.Strip = Size{W: 8, H: 8} },
		"touch keys":  func(s *Spec) { s.TouchKeys = 1 },
		"rotated":     func(s *Spec) { s.Rotated = true },
		"no key size": func(s *Spec) { s.KeySize = 0 },
		"too many":    func(s *Spec) { s.Keys, s.Columns = 66, 6 },
		"bad columns": func(s *Spec) { s.Columns = 4 },
		"protocol":    func(s *Spec) { s.Protocol = "v3" },
	} {
		s := spec
		mutate(&s)
		if _, err := NewModel(s); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

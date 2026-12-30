package deck

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/jpeg"
	"log"
)

// The Mini family (6-key module, Mini, Mini 2022, Mini Discord) speaks an older
// HID protocol: BMP key images, a 65 byte input report and a handful of
// feature reports. Layout follows https://docs.elgato.com/streamdeck/hid/mini.

// Report sizes, report id included.
const (
	v1InputReportSize   = 65
	v1OutputReportSize  = 1024
	v1FeatureReportSize = 32
)

// Feature report ids.
const (
	v1FeatureSerial   = 0x03
	v1FeatureSetting  = 0x05 // brightness
	v1FeatureCommand  = 0x0b // logo and sleep duration
	v1FeatureFirmLD   = 0xa0
	v1FeatureFirmAP2  = 0xa1
	v1FeatureFirmAP1  = 0xa2
	v1FeatureSleepGet = 0xa3
)

// Commands: the byte after the report id of a setter feature report.
const (
	v1CmdBrightness = 0x55
	v1CmdLogo       = 0x63
	v1CmdSleep      = 0xa2
)

// Layout of the feature reports.
const (
	v1OffCommand = 1
	// Brightness: 0xaa, 0xd1, 0x01, then the value.
	v1OffBrightnessMagic = 2
	v1OffBrightness      = 5
	// Sleep duration, an int32.
	v1OffSleep = 2
	// Getters: four unused bytes, then ASCII.
	v1OffText       = 5
	v1VersionLength = 12
	v1OffSleepLen   = 1
	v1OffSleepValue = 2
)

var v1BrightnessMagic = []byte{0xaa, 0xd1, 0x01}

// Output report: report id, command, then a 16 byte header and image data.
// The key byte of the header counts from 1.
const (
	v1OutKeyImage = 0x01

	v1OffChunkIndex = 2
	v1OffChunkShow  = 4
	v1OffChunkKey   = 5
	v1ChunkHeader   = 16
)

// Input report: report id, then one byte per key.
const v1MaxKeys = v1InputReportSize - 1

// BMP file layout as the host writes it: a 54 byte header, then 24 bit BGR
// rows, bottom row first.
const (
	bmpHeader  = 54
	offBMPSize = 2
	offBMPData = 10
	offBMPW    = 18
	offBMPH    = 22
	offBMPBits = 28
)

func (m Model) v1() bool { return m.Protocol == "v1" }

// v1FeatureIDs lists the feature reports the v1 descriptor declares.
var v1FeatureIDs = []byte{
	v1FeatureSerial, v1FeatureSetting, v1FeatureCommand,
	v1FeatureFirmLD, v1FeatureFirmAP2, v1FeatureFirmAP1, v1FeatureSleepGet,
}

func (d *Device) v1FeatureReport(id uint8) ([]byte, bool) {
	r := make([]byte, v1FeatureReportSize)
	r[0] = id
	version := func(v string) {
		copy(r[v1OffText:v1OffText+v1VersionLength], v)
	}
	switch id {
	case v1FeatureFirmLD:
		version(firmwareLD)
	case v1FeatureFirmAP2:
		v := d.model.FirmwareAP2
		if v == "" {
			v = firmwareAP2
		}
		version(v)
	case v1FeatureFirmAP1:
		version(firmwareAP1)
	case v1FeatureSerial:
		copy(r[v1OffText:], d.model.Serial)
	case v1FeatureSleepGet:
		d.mu.Lock()
		sleep := d.sleepBits
		d.mu.Unlock()
		r[v1OffSleepLen] = 4
		binary.LittleEndian.PutUint32(r[v1OffSleepValue:], sleep)
	default:
		return nil, false
	}
	return r, true
}

// v1SetFeature handles a setter feature report.
func (d *Device) v1SetFeature(data []byte) {
	if len(data) > v1OffCommand {
		cmd := data[v1OffCommand]
		switch {
		case data[0] == v1FeatureSetting && cmd == v1CmdBrightness && len(data) > v1OffBrightness &&
			bytes.Equal(data[v1OffBrightnessMagic:v1OffBrightness], v1BrightnessMagic):
			percent := min(int(data[v1OffBrightness]), maxBrightness)
			d.mu.Lock()
			d.brightness = percent
			d.mu.Unlock()
			d.publish(Event{Kind: EventBrightness, Value: percent})
			return
		case data[0] == v1FeatureCommand && cmd == v1CmdLogo:
			// Showing the boot logo blanks the keys.
			d.mu.Lock()
			d.clearDisplay()
			d.mu.Unlock()
			d.publish(Event{Kind: EventReset})
			return
		case data[0] == v1FeatureCommand && cmd == v1CmdSleep && len(data) >= v1OffSleep+4:
			d.mu.Lock()
			d.sleepBits = binary.LittleEndian.Uint32(data[v1OffSleep:])
			d.mu.Unlock()
			return
		}
	}
	log.Printf("deck: %s: set feature %s", d.model.ID, hexPrefix(data))
}

// v1Out handles an output report: a chunk of a key image. The host sends the
// BMP in chunks numbered from 0 or 1; the image is complete once the BMP's
// own length has arrived, or the flag byte says so. The key shows the image
// either way: there is no command to show a stored one later.
func (d *Device) v1Out(data []byte) {
	if len(data) < v1ChunkHeader || data[0] != reportIDOutput || data[1] != v1OutKeyImage {
		log.Printf("deck: %s: output report %s", d.model.ID, hexPrefix(data))
		return
	}
	// The device numbers keys from 1 here, though input reports start at 0.
	key := int(data[v1OffChunkKey]) - 1
	if key < 0 || key >= d.model.Keys() {
		log.Printf("deck: %s: bad key image chunk %s", d.model.ID, hexPrefix(data))
		return
	}
	index := data[v1OffChunkIndex]
	last := data[v1OffChunkShow] != 0
	payload := data[v1ChunkHeader:]

	d.mu.Lock()
	p := &d.v1Parts[key]
	switch {
	case p.active && index == p.next && len(p.data)+len(payload) <= maxImageBytes:
		p.data = append(p.data, payload...)
		p.next++
	case index <= 1:
		*p = v1Partial{data: append([]byte(nil), payload...), next: index + 1, active: true}
	default:
		*p = v1Partial{}
		d.mu.Unlock()
		return
	}
	complete := last
	if size, ok := bmpSize(p.data); ok && len(p.data) >= size {
		p.data, complete = p.data[:size], true
	}
	if !complete {
		d.mu.Unlock()
		return
	}
	bmp := p.data
	*p = v1Partial{}
	d.mu.Unlock()

	img, err := d.decodeBMP(bmp)
	if err != nil {
		log.Printf("deck: %s: key %d image: %v", d.model.ID, key, err)
		return
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		log.Printf("deck: %s: key %d encode: %v", d.model.ID, key, err)
		return
	}
	d.mu.Lock()
	d.keyImages[key] = buf.Bytes()
	d.mu.Unlock()
	d.publish(Event{Kind: EventKey, Index: key})
}

// v1Partial is a key image being received.
type v1Partial struct {
	data   []byte
	next   byte
	active bool
}

// bmpSize returns the file length a BMP header declares, once it has arrived.
func bmpSize(b []byte) (int, bool) {
	if len(b) < bmpHeader || b[0] != 'B' || b[1] != 'M' {
		return 0, false
	}
	size := int(binary.LittleEndian.Uint32(b[offBMPSize:]))
	return size, size >= bmpHeader && size <= maxImageBytes
}

// decodeBMP reads a key image BMP and undoes the host's transform, so the
// returned image is upright. The host turns the image 90 degrees clockwise
// and writes the BMP, which with the BMP's bottom-up rows amounts to a
// transpose: sent(x, y) is upright(y, x).
func (d *Device) decodeBMP(b []byte) (image.Image, error) {
	le := binary.LittleEndian
	size := d.model.KeySize
	if len(b) < bmpHeader || b[0] != 'B' || b[1] != 'M' {
		return nil, fmt.Errorf("not a BMP")
	}
	var dimensions struct{ Width, Height int32 }
	if _, err := binary.Decode(b[offBMPW:offBMPH+4], le, &dimensions); err != nil {
		return nil, fmt.Errorf("invalid BMP dimensions: %w", err)
	}
	w, h := int64(dimensions.Width), int64(dimensions.Height)
	topDown := h < 0
	if topDown {
		h = -h
	}
	bits := int(le.Uint16(b[offBMPBits:]))
	if w != int64(size) || h != int64(size) || (bits != 24 && bits != 32) {
		return nil, fmt.Errorf("expected a %dx%d 24 or 32 bit BMP, got %dx%d, %d bit", size, size, w, h, bits)
	}
	bytesPerPixel := bits / 8
	stride := (size*bytesPerPixel + 3) &^ 3
	offset := int(le.Uint32(b[offBMPData:]))
	if offset < bmpHeader || int64(offset)+int64(stride)*int64(size) > int64(len(b)) {
		return nil, fmt.Errorf("truncated BMP")
	}
	upright := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		row := y
		if !topDown {
			row = size - 1 - y
		}
		for x := range size {
			p := b[offset+row*stride+x*bytesPerPixel:]
			i := upright.PixOffset(y, x)
			upright.Pix[i], upright.Pix[i+1], upright.Pix[i+2], upright.Pix[i+3] = p[2], p[1], p[0], 0xff
		}
	}
	return upright, nil
}

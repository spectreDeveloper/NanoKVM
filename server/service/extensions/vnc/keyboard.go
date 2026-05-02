package vnc

import "NanoKVM-Server/service/hid"

const (
	hidLeftCtrl  = 0x01
	hidLeftShift = 0x02
	hidLeftAlt   = 0x04
	hidLeftMeta  = 0x08
	hidRightCtrl = 0x10
	hidRightAlt  = 0x40
	hidRightMeta = 0x80
)

type keyStroke struct {
	code     byte
	modifier byte
}

type vncKeyboard struct {
	hid     *hid.Hid
	pressed map[uint32]keyStroke
}

func newVNCKeyboard(device *hid.Hid) *vncKeyboard {
	return &vncKeyboard{
		hid:     device,
		pressed: make(map[uint32]keyStroke),
	}
}

func (k *vncKeyboard) Handle(keysym uint32, down bool) {
	stroke, ok := keysymToHID(keysym)
	if !ok {
		return
	}

	if down {
		k.pressed[keysym] = stroke
	} else {
		delete(k.pressed, keysym)
	}

	k.hid.WriteHid0(k.report())
}

func (k *vncKeyboard) report() []byte {
	report := make([]byte, 8)
	index := 2

	for _, stroke := range k.pressed {
		report[0] |= stroke.modifier
		if stroke.code == 0 {
			continue
		}
		if index >= len(report) {
			break
		}
		report[index] = stroke.code
		index++
	}

	return report
}

func keysymToHID(keysym uint32) (keyStroke, bool) {
	switch {
	case keysym >= 'a' && keysym <= 'z':
		return keyStroke{code: byte(keysym-'a') + 0x04}, true
	case keysym >= 'A' && keysym <= 'Z':
		return keyStroke{code: byte(keysym-'A') + 0x04, modifier: hidLeftShift}, true
	case keysym >= '1' && keysym <= '9':
		return keyStroke{code: byte(keysym-'1') + 0x1e}, true
	case keysym == '0':
		return keyStroke{code: 0x27}, true
	}

	if stroke, ok := asciiKeys[keysym]; ok {
		return stroke, true
	}
	if stroke, ok := specialKeys[keysym]; ok {
		return stroke, true
	}

	return keyStroke{}, false
}

var asciiKeys = map[uint32]keyStroke{
	' ':  {code: 0x2c},
	'-':  {code: 0x2d},
	'_':  {code: 0x2d, modifier: hidLeftShift},
	'=':  {code: 0x2e},
	'+':  {code: 0x2e, modifier: hidLeftShift},
	'[':  {code: 0x2f},
	'{':  {code: 0x2f, modifier: hidLeftShift},
	']':  {code: 0x30},
	'}':  {code: 0x30, modifier: hidLeftShift},
	'\\': {code: 0x31},
	'|':  {code: 0x31, modifier: hidLeftShift},
	';':  {code: 0x33},
	':':  {code: 0x33, modifier: hidLeftShift},
	'\'': {code: 0x34},
	'"':  {code: 0x34, modifier: hidLeftShift},
	'`':  {code: 0x35},
	'~':  {code: 0x35, modifier: hidLeftShift},
	',':  {code: 0x36},
	'<':  {code: 0x36, modifier: hidLeftShift},
	'.':  {code: 0x37},
	'>':  {code: 0x37, modifier: hidLeftShift},
	'/':  {code: 0x38},
	'?':  {code: 0x38, modifier: hidLeftShift},
	'!':  {code: 0x1e, modifier: hidLeftShift},
	'@':  {code: 0x1f, modifier: hidLeftShift},
	'#':  {code: 0x20, modifier: hidLeftShift},
	'$':  {code: 0x21, modifier: hidLeftShift},
	'%':  {code: 0x22, modifier: hidLeftShift},
	'^':  {code: 0x23, modifier: hidLeftShift},
	'&':  {code: 0x24, modifier: hidLeftShift},
	'*':  {code: 0x25, modifier: hidLeftShift},
	'(':  {code: 0x26, modifier: hidLeftShift},
	')':  {code: 0x27, modifier: hidLeftShift},
}

var specialKeys = map[uint32]keyStroke{
	0xff08: {code: 0x2a},             // BackSpace
	0xff09: {code: 0x2b},             // Tab
	0xff0d: {code: 0x28},             // Return
	0xff1b: {code: 0x29},             // Escape
	0xff50: {code: 0x4a},             // Home
	0xff51: {code: 0x50},             // Left
	0xff52: {code: 0x52},             // Up
	0xff53: {code: 0x4f},             // Right
	0xff54: {code: 0x51},             // Down
	0xff55: {code: 0x4b},             // Page Up
	0xff56: {code: 0x4e},             // Page Down
	0xff57: {code: 0x4d},             // End
	0xff63: {code: 0x49},             // Insert
	0xffff: {code: 0x4c},             // Delete
	0xffbe: {code: 0x3a},             // F1
	0xffbf: {code: 0x3b},             // F2
	0xffc0: {code: 0x3c},             // F3
	0xffc1: {code: 0x3d},             // F4
	0xffc2: {code: 0x3e},             // F5
	0xffc3: {code: 0x3f},             // F6
	0xffc4: {code: 0x40},             // F7
	0xffc5: {code: 0x41},             // F8
	0xffc6: {code: 0x42},             // F9
	0xffc7: {code: 0x43},             // F10
	0xffc8: {code: 0x44},             // F11
	0xffc9: {code: 0x45},             // F12
	0xffe1: {modifier: hidLeftShift}, // Shift_L
	0xffe2: {modifier: hidLeftShift}, // Shift_R
	0xffe3: {modifier: hidLeftCtrl},  // Control_L
	0xffe4: {modifier: hidRightCtrl}, // Control_R
	0xffe7: {modifier: hidLeftMeta},  // Meta_L
	0xffe8: {modifier: hidRightMeta}, // Meta_R
	0xffe9: {modifier: hidLeftAlt},   // Alt_L
	0xffea: {modifier: hidRightAlt},  // Alt_R
	0xffeb: {modifier: hidLeftMeta},  // Super_L
	0xffec: {modifier: hidRightMeta}, // Super_R
	0xffe5: {code: 0x39},             // Caps Lock
	0xff14: {code: 0x47},             // Scroll Lock
	0xff7f: {code: 0x53},             // Num Lock
	0xff13: {code: 0x48},             // Pause
	0xff61: {code: 0x46},             // Print Screen
}

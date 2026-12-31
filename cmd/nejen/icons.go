package main

// Characters in the NEGEN Icons font, from U+100000 up: a Private Use plane no
// other icon font touches. config/fonts/README.md describes each one.
const (
	iconSun         = "\U0010000c"
	iconMoon        = "\U0010000d"
	iconSquare      = "\U0010001b"
	iconLayout      = "\U0010002d"
	iconLock        = "\U00100037"
	iconBolt        = "\U00100044"
	iconMonitor     = "\U00100055"
	iconCoffee      = "\U00100059"
	iconBell        = "\U00100073"
	iconBellOff     = "\U00100074"
	iconKeyboard    = "\U00100075"
	iconKeyboardOff = "\U00100076"
	iconRecord      = "\U00100077"
)

// batteryIcon changes at 10%, 40% and 70%, the same steps the bar uses.
func batteryIcon(percent int) string {
	switch {
	case percent < 10:
		return "\U0010005b"
	case percent < 40:
		return "\U0010005c"
	case percent < 70:
		return "\U0010005d"
	}
	return "\U0010005e"
}

// barIcon names the font, or waybar would use the bar's typeface.
func barIcon(glyph string) string {
	return "<span font='Negen Icons'>" + glyph + "</span>"
}

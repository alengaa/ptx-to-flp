package ptx

// Pro Tools colour palette (the 3 x 23 grid of the Color Palette window, Pro Tools 12.5).
//
// A track stores its colour as one number: 24*row + column (column 1-23, row 1-3), so 1:1 = 25,
// 1:2 = 49, 22:3 = 94. The value 0xFFFE means "default colour" and nothing is stored in that
// case; the default depends on the kind of track (see DefaultColorOf).
// The hex values were read from a screenshot of the palette on screen (rows: top, middle, bottom).

var ptPalette = [3][23]string{
	{"#2C00FC", "#5600FC", "#8800FC", "#BF00FC", "#BE00C0", "#BD0088", "#BD0054", "#BC000D", "#BD1E0D", "#BD520E", "#BE8911", "#C0C514", "#89C511", "#57C610", "#2EC60F", "#1CC60E", "#1EC654", "#20C488", "#23C3C1", "#27C1FD", "#2184FC", "#1C4AFC", "#1900FC"},
	{"#1E00A3", "#3700A3", "#5500A3", "#7400A4", "#7C0089", "#7B0066", "#7A0046", "#7A000B", "#7A120B", "#7A310C", "#7B510D", "#898010", "#66800E", "#48800D", "#2D800C", "#18800C", "#158033", "#167F51", "#1A8C7E", "#1D8DA4", "#1969A4", "#1646A3", "#1423A3"},
	{"#14005F", "#21005F", "#31005F", "#41005F", "#4B0057", "#470042", "#470031", "#47000B", "#470C0B", "#471C0B", "#472C0C", "#574D0F", "#424A0C", "#324A0C", "#234A0C", "#154B0B", "#0F4A1D", "#0F4A2C", "#14594C", "#16595F", "#14475F", "#13355F", "#11225F"},
}

// paletteHex returns the hex of a stored colour number, or "" when it is not a palette colour.
func paletteHex(v int) string {
	if v < 25 || v > 24*3+23 {
		return ""
	}
	row, col := v/24, v%24
	if col < 1 || col > 23 || row < 1 || row > 3 {
		return ""
	}
	return ptPalette[row-1][col-1]
}

// DefaultColor is the colour Pro Tools shows for a track left on "default": column:row of the
// palette per kind of track. The master fader's default is a dark red.
func DefaultColor(kind string) string {
	switch kind {
	case "aux":
		return ptPalette[2][13] // 14:3
	case "master":
		return ptPalette[2][7] // 8:3
	}
	return ptPalette[2][21] // 22:3
}

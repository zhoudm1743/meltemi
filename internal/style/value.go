package style

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Color is an RGBA color with 8 bits per channel.
type Color struct {
	R, G, B, A uint8
}

// ParseColor parses a hex color (#RGB, #RGBA, #RRGGBB, #RRGGBBAA), an
// rgb()/rgba() or hsl()/hsla() function in either the comma form or the
// space form with an optional /alpha, or any CSS named color (the extended
// color keywords) plus transparent.
func ParseColor(s string) (Color, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "#") {
		return parseHexColor(s[1:])
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "rgb(") || strings.HasPrefix(lower, "rgba(") ||
		strings.HasPrefix(lower, "hsl(") || strings.HasPrefix(lower, "hsla(") {
		return parseColorFunction(lower)
	}
	name := strings.ToLower(s)
	if name == "transparent" {
		return Color{0, 0, 0, 0}, nil
	}
	if color, ok := namedColors[name]; ok {
		return color, nil
	}
	return Color{}, fmt.Errorf("unsupported color %q: use #RGB, #RGBA, #RRGGBB, #RRGGBBAA, rgb()/rgba(), hsl()/hsla() or a CSS named color", s)
}

// namedColors is the extended CSS color keyword set (CSS Color 3 plus
// rebeccapurple), values as standardized. Aliases (cyan/aqua, magenta/
// fuchsia, the grey spellings) are included so stylesheets written for
// browsers resolve identically. transparent is handled separately.
var namedColors = map[string]Color{
	"aliceblue":            {0xf0, 0xf8, 0xff, 0xff},
	"antiquewhite":         {0xfa, 0xeb, 0xd7, 0xff},
	"aqua":                 {0x00, 0xff, 0xff, 0xff},
	"aquamarine":           {0x7f, 0xff, 0xd4, 0xff},
	"azure":                {0xf0, 0xff, 0xff, 0xff},
	"beige":                {0xf5, 0xf5, 0xdc, 0xff},
	"bisque":               {0xff, 0xe4, 0xc4, 0xff},
	"black":                {0x00, 0x00, 0x00, 0xff},
	"blanchedalmond":       {0xff, 0xeb, 0xcd, 0xff},
	"blue":                 {0x00, 0x00, 0xff, 0xff},
	"blueviolet":           {0x8a, 0x2b, 0xe2, 0xff},
	"brown":                {0xa5, 0x2a, 0x2a, 0xff},
	"burlywood":            {0xde, 0xb8, 0x87, 0xff},
	"cadetblue":            {0x5f, 0x9e, 0xa0, 0xff},
	"chartreuse":           {0x7f, 0xff, 0x00, 0xff},
	"chocolate":            {0xd2, 0x69, 0x1e, 0xff},
	"coral":                {0xff, 0x7f, 0x50, 0xff},
	"cornflowerblue":       {0x64, 0x95, 0xed, 0xff},
	"cornsilk":             {0xff, 0xf8, 0xdc, 0xff},
	"crimson":              {0xdc, 0x14, 0x3c, 0xff},
	"cyan":                 {0x00, 0xff, 0xff, 0xff},
	"darkblue":             {0x00, 0x00, 0x8b, 0xff},
	"darkcyan":             {0x00, 0x8b, 0x8b, 0xff},
	"darkgoldenrod":        {0xb8, 0x86, 0x0b, 0xff},
	"darkgray":             {0xa9, 0xa9, 0xa9, 0xff},
	"darkgreen":            {0x00, 0x64, 0x00, 0xff},
	"darkgrey":             {0xa9, 0xa9, 0xa9, 0xff},
	"darkkhaki":            {0xbd, 0xb7, 0x6b, 0xff},
	"darkmagenta":          {0x8b, 0x00, 0x8b, 0xff},
	"darkolivegreen":       {0x55, 0x6b, 0x2f, 0xff},
	"darkorange":           {0xff, 0x8c, 0x00, 0xff},
	"darkorchid":           {0x99, 0x32, 0xcc, 0xff},
	"darkred":              {0x8b, 0x00, 0x00, 0xff},
	"darksalmon":           {0xe9, 0x96, 0x7a, 0xff},
	"darkseagreen":         {0x8f, 0xbc, 0x8f, 0xff},
	"darkslateblue":        {0x48, 0x3d, 0x8b, 0xff},
	"darkslategray":        {0x2f, 0x4f, 0x4f, 0xff},
	"darkslategrey":        {0x2f, 0x4f, 0x4f, 0xff},
	"darkturquoise":        {0x00, 0xce, 0xd1, 0xff},
	"darkviolet":           {0x94, 0x00, 0xd3, 0xff},
	"deeppink":             {0xff, 0x14, 0x93, 0xff},
	"deepskyblue":          {0x00, 0xbf, 0xff, 0xff},
	"dimgray":              {0x69, 0x69, 0x69, 0xff},
	"dimgrey":              {0x69, 0x69, 0x69, 0xff},
	"dodgerblue":           {0x1e, 0x90, 0xff, 0xff},
	"firebrick":            {0xb2, 0x22, 0x22, 0xff},
	"floralwhite":          {0xff, 0xfa, 0xf0, 0xff},
	"forestgreen":          {0x22, 0x8b, 0x22, 0xff},
	"fuchsia":              {0xff, 0x00, 0xff, 0xff},
	"gainsboro":            {0xdc, 0xdc, 0xdc, 0xff},
	"ghostwhite":           {0xf8, 0xf8, 0xff, 0xff},
	"gold":                 {0xff, 0xd7, 0x00, 0xff},
	"goldenrod":            {0xda, 0xa5, 0x20, 0xff},
	"gray":                 {0x80, 0x80, 0x80, 0xff},
	"green":                {0x00, 0x80, 0x00, 0xff},
	"greenyellow":          {0xad, 0xff, 0x2f, 0xff},
	"grey":                 {0x80, 0x80, 0x80, 0xff},
	"honeydew":             {0xf0, 0xff, 0xf0, 0xff},
	"hotpink":              {0xff, 0x69, 0xb4, 0xff},
	"indianred":            {0xcd, 0x5c, 0x5c, 0xff},
	"indigo":               {0x4b, 0x00, 0x82, 0xff},
	"ivory":                {0xff, 0xff, 0xf0, 0xff},
	"khaki":                {0xf0, 0xe6, 0x8c, 0xff},
	"lavender":             {0xe6, 0xe6, 0xfa, 0xff},
	"lavenderblush":        {0xff, 0xf0, 0xf5, 0xff},
	"lawngreen":            {0x7c, 0xfc, 0x00, 0xff},
	"lemonchiffon":         {0xff, 0xfa, 0xcd, 0xff},
	"lightblue":            {0xad, 0xd8, 0xe6, 0xff},
	"lightcoral":           {0xf0, 0x80, 0x80, 0xff},
	"lightcyan":            {0xe0, 0xff, 0xff, 0xff},
	"lightgoldenrodyellow": {0xfa, 0xfa, 0xd2, 0xff},
	"lightgray":            {0xd3, 0xd3, 0xd3, 0xff},
	"lightgreen":           {0x90, 0xee, 0x90, 0xff},
	"lightgrey":            {0xd3, 0xd3, 0xd3, 0xff},
	"lightpink":            {0xff, 0xb6, 0xc1, 0xff},
	"lightsalmon":          {0xff, 0xa0, 0x7a, 0xff},
	"lightseagreen":        {0x20, 0xb2, 0xaa, 0xff},
	"lightskyblue":         {0x87, 0xce, 0xfa, 0xff},
	"lightslategray":       {0x77, 0x88, 0x99, 0xff},
	"lightslategrey":       {0x77, 0x88, 0x99, 0xff},
	"lightsteelblue":       {0xb0, 0xc4, 0xde, 0xff},
	"lightyellow":          {0xff, 0xff, 0xe0, 0xff},
	"lime":                 {0x00, 0xff, 0x00, 0xff},
	"limegreen":            {0x32, 0xcd, 0x32, 0xff},
	"linen":                {0xfa, 0xf0, 0xe6, 0xff},
	"magenta":              {0xff, 0x00, 0xff, 0xff},
	"maroon":               {0x80, 0x00, 0x00, 0xff},
	"mediumaquamarine":     {0x66, 0xcd, 0xaa, 0xff},
	"mediumblue":           {0x00, 0x00, 0xcd, 0xff},
	"mediumorchid":         {0xba, 0x55, 0xd3, 0xff},
	"mediumpurple":         {0x93, 0x70, 0xdb, 0xff},
	"mediumseagreen":       {0x3c, 0xb3, 0x71, 0xff},
	"mediumslateblue":      {0x7b, 0x68, 0xee, 0xff},
	"mediumspringgreen":    {0x00, 0xfa, 0x9a, 0xff},
	"mediumturquoise":      {0x48, 0xd1, 0xcc, 0xff},
	"mediumvioletred":      {0xc7, 0x15, 0x85, 0xff},
	"midnightblue":         {0x19, 0x19, 0x70, 0xff},
	"mintcream":            {0xf5, 0xff, 0xfa, 0xff},
	"mistyrose":            {0xff, 0xe4, 0xe1, 0xff},
	"moccasin":             {0xff, 0xe4, 0xb5, 0xff},
	"navajowhite":          {0xff, 0xde, 0xad, 0xff},
	"navy":                 {0x00, 0x00, 0x80, 0xff},
	"oldlace":              {0xfd, 0xf5, 0xe6, 0xff},
	"olive":                {0x80, 0x80, 0x00, 0xff},
	"olivedrab":            {0x6b, 0x8e, 0x23, 0xff},
	"orange":               {0xff, 0xa5, 0x00, 0xff},
	"orangered":            {0xff, 0x45, 0x00, 0xff},
	"orchid":               {0xda, 0x70, 0xd6, 0xff},
	"palegoldenrod":        {0xee, 0xe8, 0xaa, 0xff},
	"palegreen":            {0x98, 0xfb, 0x98, 0xff},
	"paleturquoise":        {0xaf, 0xee, 0xee, 0xff},
	"palevioletred":        {0xdb, 0x70, 0x93, 0xff},
	"papayawhip":           {0xff, 0xef, 0xd5, 0xff},
	"peachpuff":            {0xff, 0xda, 0xb9, 0xff},
	"peru":                 {0xcd, 0x85, 0x3f, 0xff},
	"pink":                 {0xff, 0xc0, 0xcb, 0xff},
	"plum":                 {0xdd, 0xa0, 0xdd, 0xff},
	"powderblue":           {0xb0, 0xe0, 0xe6, 0xff},
	"purple":               {0x80, 0x00, 0x80, 0xff},
	"rebeccapurple":        {0x66, 0x33, 0x99, 0xff},
	"red":                  {0xff, 0x00, 0x00, 0xff},
	"rosybrown":            {0xbc, 0x8f, 0x8f, 0xff},
	"royalblue":            {0x41, 0x69, 0xe1, 0xff},
	"saddlebrown":          {0x8b, 0x45, 0x13, 0xff},
	"salmon":               {0xfa, 0x80, 0x72, 0xff},
	"sandybrown":           {0xf4, 0xa4, 0x60, 0xff},
	"seagreen":             {0x2e, 0x8b, 0x57, 0xff},
	"seashell":             {0xff, 0xf5, 0xee, 0xff},
	"sienna":               {0xa0, 0x52, 0x2d, 0xff},
	"silver":               {0xc0, 0xc0, 0xc0, 0xff},
	"skyblue":              {0x87, 0xce, 0xeb, 0xff},
	"slateblue":            {0x6a, 0x5a, 0xcd, 0xff},
	"slategray":            {0x70, 0x80, 0x90, 0xff},
	"slategrey":            {0x70, 0x80, 0x90, 0xff},
	"snow":                 {0xff, 0xfa, 0xfa, 0xff},
	"springgreen":          {0x00, 0xff, 0x7f, 0xff},
	"steelblue":            {0x46, 0x82, 0xb4, 0xff},
	"tan":                  {0xd2, 0xb4, 0x8c, 0xff},
	"teal":                 {0x00, 0x80, 0x80, 0xff},
	"thistle":              {0xd8, 0xbf, 0xd8, 0xff},
	"tomato":               {0xff, 0x63, 0x47, 0xff},
	"turquoise":            {0x40, 0xe0, 0xd0, 0xff},
	"violet":               {0xee, 0x82, 0xee, 0xff},
	"wheat":                {0xf5, 0xde, 0xb3, 0xff},
	"white":                {0xff, 0xff, 0xff, 0xff},
	"whitesmoke":           {0xf5, 0xf5, 0xf5, 0xff},
	"yellow":               {0xff, 0xff, 0x00, 0xff},
	"yellowgreen":          {0x9a, 0xcd, 0x32, 0xff},
}

// parseColorFunction parses the rgb()/rgba()/hsl()/hsla() functions in
// both syntaxes CSS accepts: comma separated channels, or space separated
// channels with an optional "/ alpha". rgb() and rgba() are aliases, as
// are hsl() and hsla(); each accepts three channels plus an optional alpha.
func parseColorFunction(s string) (Color, error) {
	invalid := fmt.Errorf("invalid color %q", s)
	open := strings.IndexByte(s, '(')
	if open < 0 || !strings.HasSuffix(s, ")") {
		return Color{}, invalid
	}
	name := s[:open]
	body := s[open+1 : len(s)-1]

	alphaPart := ""
	if slash := strings.IndexByte(body, '/'); slash >= 0 {
		alphaPart = strings.TrimSpace(body[slash+1:])
		body = body[:slash]
	}
	var tokens []string
	if strings.Contains(body, ",") {
		for _, part := range strings.Split(body, ",") {
			tokens = append(tokens, strings.TrimSpace(part))
		}
	} else {
		tokens = strings.Fields(body)
	}
	// The legacy comma form carries alpha as a fourth channel.
	if alphaPart == "" && len(tokens) == 4 {
		alphaPart = tokens[3]
		tokens = tokens[:3]
	}
	if len(tokens) != 3 || tokens[0] == "" || tokens[1] == "" || tokens[2] == "" {
		return Color{}, invalid
	}

	color, err := parseChannels(name, tokens)
	if err != nil {
		return Color{}, invalid
	}
	if alphaPart == "" {
		color.A = 0xff
		return color, nil
	}
	alpha, err := parseAlphaChannel(alphaPart)
	if err != nil {
		return Color{}, invalid
	}
	color.A = alpha
	return color, nil
}

// parseChannels converts three channel tokens of an rgb()-family or
// hsl()-family function to RGB.
func parseChannels(name string, tokens []string) (Color, error) {
	switch name {
	case "rgb", "rgba":
		var color Color
		values := make([]uint8, 3)
		for i, token := range tokens {
			value, err := parseRGBChannel(token)
			if err != nil {
				return Color{}, err
			}
			values[i] = value
		}
		color.R, color.G, color.B = values[0], values[1], values[2]
		return color, nil
	case "hsl", "hsla":
		hue, ok := parseCSSNumber(strings.TrimSuffix(tokens[0], "deg"))
		if !ok || strings.HasSuffix(tokens[0], "%") {
			return Color{}, fmt.Errorf("invalid hue %q", tokens[0])
		}
		saturation, err := parsePercent(tokens[1])
		if err != nil || !strings.HasSuffix(tokens[1], "%") {
			return Color{}, fmt.Errorf("invalid saturation %q", tokens[1])
		}
		lightness, err := parsePercent(tokens[2])
		if err != nil || !strings.HasSuffix(tokens[2], "%") {
			return Color{}, fmt.Errorf("invalid lightness %q", tokens[2])
		}
		return hslToRGB(hue, saturation, lightness), nil
	}
	return Color{}, fmt.Errorf("unsupported color function %q", name)
}

// hslToRGB converts HSL (hue in degrees, saturation and lightness in
// [0,1]) to the 8-bit RGB color. The hue wraps around the circle.
func hslToRGB(hue, saturation, lightness float64) Color {
	hue = math.Mod(math.Mod(hue, 360)+360, 360) / 60
	chroma := (1 - math.Abs(2*lightness-1)) * saturation
	x := chroma * (1 - math.Abs(math.Mod(hue, 2)-1))
	var r, g, b float64
	switch {
	case hue < 1:
		r, g, b = chroma, x, 0
	case hue < 2:
		r, g, b = x, chroma, 0
	case hue < 3:
		r, g, b = 0, chroma, x
	case hue < 4:
		r, g, b = 0, x, chroma
	case hue < 5:
		r, g, b = x, 0, chroma
	default:
		r, g, b = chroma, 0, x
	}
	m := lightness - chroma/2
	return Color{
		R: uint8(math.Round((r + m) * 255)),
		G: uint8(math.Round((g + m) * 255)),
		B: uint8(math.Round((b + m) * 255)),
	}
}

// parseRGBChannel parses one rgb() channel: an integer 0-255 or a
// percentage (rounded to the nearest 8-bit value).
func parseRGBChannel(s string) (uint8, error) {
	if strings.HasSuffix(s, "%") {
		fraction, err := parsePercent(s)
		if err != nil {
			return 0, err
		}
		return uint8(math.Round(fraction * 0xff)), nil
	}
	value, err := strconv.ParseUint(s, 10, 16)
	if err != nil || value > 0xff {
		return 0, fmt.Errorf("channel %q out of range", s)
	}
	return uint8(value), nil
}

// parseAlphaChannel parses an rgba() alpha: a number in [0, 1] or a
// percentage, converted to the 0-255 range.
func parseAlphaChannel(s string) (uint8, error) {
	if strings.HasSuffix(s, "%") {
		fraction, err := parsePercent(s)
		if err != nil {
			return 0, err
		}
		return uint8(math.Round(fraction * 0xff)), nil
	}
	value, ok := parseCSSNumber(s)
	if !ok || value < 0 || value > 1 {
		return 0, fmt.Errorf("alpha %q out of range", s)
	}
	return uint8(math.Round(value * 0xff)), nil
}

// parsePercent parses "N%" into its fractional value. Only the plain
// unsigned decimal grammar of parseNumber is accepted.
func parsePercent(s string) (float64, error) {
	value, ok := parseNumber(strings.TrimSuffix(s, "%"))
	if !ok || value > 100 {
		return 0, fmt.Errorf("percentage %q out of range", s)
	}
	return value / 100, nil
}

func parseHexColor(hex string) (Color, error) {
	invalid := fmt.Errorf("invalid hex color %q: use #RGB, #RGBA, #RRGGBB or #RRGGBBAA", "#"+hex)
	n := len(hex)
	if n != 3 && n != 4 && n != 6 && n != 8 {
		return Color{}, invalid
	}
	digits := make([]byte, 0, 4)
	if n == 3 || n == 4 {
		for i := 0; i < n; i++ {
			v, ok := hexNibble(hex[i])
			if !ok {
				return Color{}, invalid
			}
			digits = append(digits, v<<4|v)
		}
		if n == 3 {
			digits = append(digits, 0xff)
		}
	} else {
		for i := 0; i < n; i += 2 {
			hi, ok1 := hexNibble(hex[i])
			lo, ok2 := hexNibble(hex[i+1])
			if !ok1 || !ok2 {
				return Color{}, invalid
			}
			digits = append(digits, hi<<4|lo)
		}
		if n == 6 {
			digits = append(digits, 0xff)
		}
	}
	return Color{R: digits[0], G: digits[1], B: digits[2], A: digits[3]}, nil
}

func hexNibble(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// Dimension is a length in logical units. Only px and bare 0 exist.
type Dimension struct {
	Value float64
}

// ParseDimension parses "0" (with any number of zero decimals) or a
// non-negative px length such as "12px". Other units and percentages are
// rejected.
func ParseDimension(s string) (Dimension, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Dimension{}, fmt.Errorf("empty length: use a px value such as \"12px\" or bare 0")
	}
	if strings.HasSuffix(s, "px") {
		v, ok := parseNumber(s[:len(s)-2])
		if !ok {
			return Dimension{}, fmt.Errorf("invalid length %q: px values must be non-negative numbers", s)
		}
		return Dimension{Value: v}, nil
	}
	if v, ok := parseNumber(s); ok && v == 0 {
		return Dimension{Value: 0}, nil
	}
	return Dimension{}, fmt.Errorf("unsupported length %q: only px units and bare 0 are supported", s)
}

// ParseOpacity parses a CSS number in the inclusive range [0, 1].
// ParseOpacity parses a CSS opacity: a number in the inclusive range [0, 1]
// or a percentage of the same range.
func ParseOpacity(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "%") {
		fraction, err := parsePercent(s)
		if err != nil {
			return 0, fmt.Errorf("invalid opacity %q: use a number from 0 to 1 or a percentage", s)
		}
		return fraction, nil
	}
	value, ok := parseCSSNumber(s)
	if !ok || value < 0 || value > 1 {
		return 0, fmt.Errorf("invalid opacity %q: use a number from 0 to 1 or a percentage", s)
	}
	return value, nil
}

// parseCSSNumber scans an optional sign, decimal significand and optional
// exponent. It is separate from parseNumber so dimensions keep their narrower
// unsigned grammar. A trailing decimal point and non-finite names are rejected.
func parseCSSNumber(s string) (float64, bool) {
	if s == "" {
		return 0, false
	}
	i := 0
	if s[i] == '+' || s[i] == '-' {
		i++
		if i == len(s) {
			return 0, false
		}
	}
	digits := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
		digits++
	}
	if i < len(s) && s[i] == '.' {
		i++
		fractionStart := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			digits++
		}
		if i == fractionStart {
			return 0, false
		}
	}
	if digits == 0 {
		return 0, false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		exponentStart := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == exponentStart {
			return 0, false
		}
	}
	if i != len(s) {
		return 0, false
	}
	value, err := strconv.ParseFloat(s, 64)
	if err != nil && value != 0 {
		return 0, false
	}
	return value, true
}

// parseNumber scans a non-negative decimal literal: digits with at most
// one dot. It rejects signs, exponents, a trailing dot without fractional
// digits ("1.") and empty input, while ".5" stays valid.
func parseNumber(s string) (float64, bool) {
	if s == "" {
		return 0, false
	}
	intPart := s
	fracPart := ""
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		intPart = s[:dot]
		fracPart = s[dot+1:]
		if fracPart == "" {
			return 0, false
		}
	}
	if intPart == "" && fracPart == "" {
		return 0, false
	}
	if !isDigits(intPart) || !isDigits(fracPart) {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// isDigits reports whether s is non-empty ASCII digits. An empty intPart
// is allowed (".5") because the caller checks that at least one side is
// non-empty and the fractional side is non-empty when a dot exists.
func isDigits(s string) bool {
	if s == "" {
		return true
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// ParseCursor parses a pointer shape keyword: default, pointer, text or
// crosshair (case-insensitive). The value is stored lowercased.
func ParseCursor(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "default":
		return "default", nil
	case "pointer":
		return "pointer", nil
	case "text":
		return "text", nil
	case "crosshair":
		return "crosshair", nil
	}
	return "", fmt.Errorf("unsupported cursor %q: use default, pointer, text or crosshair", s)
}

// ParseBorderStyle parses the border style keyword: solid, dashed,
// dotted or none.
func ParseBorderStyle(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "solid":
		return "solid", nil
	case "dashed":
		return "dashed", nil
	case "dotted":
		return "dotted", nil
	case "none":
		return "none", nil
	}
	return "", fmt.Errorf("unsupported border style %q: use solid, dashed, dotted or none", s)
}

// Border is a parsed border shorthand: a width, a color and a stroke style.
type Border struct {
	Width Dimension
	Color Color
	Style string // "solid", "dashed" or "dotted"; empty for none
}

// ParseBorder parses "<width> <style> <color>" with a solid, dashed or
// dotted style, or the keyword none which yields a zero-width, fully
// transparent border.
func ParseBorder(s string) (Border, error) {
	if strings.EqualFold(strings.TrimSpace(s), "none") {
		return Border{}, nil
	}
	fields := strings.Fields(s)
	if len(fields) != 3 {
		return Border{}, fmt.Errorf("border requires \"<width> <style> <color>\", got %q", s)
	}
	style, err := ParseBorderStyle(fields[1])
	if err != nil {
		return Border{}, err
	}
	if style == "none" {
		return Border{}, fmt.Errorf("border style none takes no width or color: use \"border: none\"")
	}
	width, err := ParseDimension(fields[0])
	if err != nil {
		return Border{}, fmt.Errorf("invalid border width: %v", err)
	}
	color, err := ParseColor(fields[2])
	if err != nil {
		return Border{}, fmt.Errorf("invalid border color: %v", err)
	}
	return Border{Width: width, Color: color, Style: style}, nil
}

// ParseJustifyContent parses the main-axis distribution of a container:
// start, center, end or space-between.
func ParseJustifyContent(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "start":
		return "start", nil
	case "center":
		return "center", nil
	case "end":
		return "end", nil
	case "space-between":
		return "space-between", nil
	}
	return "", fmt.Errorf("unsupported justify-content %q: use start, center, end or space-between", s)
}

// ParseCrossAlignment parses the cross-axis alignment of a container or a
// single child: start, center or end. The zero value (stretch) is the
// default and has no keyword in this subset.
func ParseCrossAlignment(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "start":
		return "start", nil
	case "center":
		return "center", nil
	case "end":
		return "end", nil
	}
	return "", fmt.Errorf("unsupported alignment %q: use start, center or end", s)
}

// MarginWidth is one margin side: a px length or auto, which absorbs free
// space in the layout pass.
type MarginWidth struct {
	Value float64
	Auto  bool
}

// ParseMarginWidth parses a single margin side: "auto" or a px length.
func ParseMarginWidth(s string) (MarginWidth, error) {
	if strings.EqualFold(strings.TrimSpace(s), "auto") {
		return MarginWidth{Auto: true}, nil
	}
	dimension, err := ParseDimension(s)
	if err != nil {
		return MarginWidth{}, err
	}
	return MarginWidth{Value: dimension.Value}, nil
}

// ParseMargin parses the margin shorthand: one to four margin widths. The
// CSS shorthand expansion into individual sides is left to the consumer.
func ParseMargin(s string) ([]MarginWidth, error) {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return nil, fmt.Errorf("margin requires at least one value")
	}
	if len(fields) > 4 {
		return nil, fmt.Errorf("margin accepts at most four values, got %d", len(fields))
	}
	sides := make([]MarginWidth, len(fields))
	for i, field := range fields {
		side, err := ParseMarginWidth(field)
		if err != nil {
			return nil, fmt.Errorf("invalid margin value %q: %v", field, err)
		}
		sides[i] = side
	}
	return sides, nil
}

// ParseFontWeight validates a CSS font-weight value: normal, bold, or a
// numeric weight 100-900 in steps of 100.
func ParseFontWeight(s string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(s))
	switch value {
	case "normal", "bold":
		return value, nil
	}
	number, err := strconv.Atoi(value)
	if err != nil || number < 100 || number > 900 || number%100 != 0 {
		return "", fmt.Errorf("unsupported font weight %q: use normal, bold or 100-900", s)
	}
	return value, nil
}

// ParseFontStyle validates a CSS font-style value: normal, italic or
// oblique (oblique renders as synthetic italic).
func ParseFontStyle(s string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(s))
	switch value {
	case "normal", "italic", "oblique":
		return value, nil
	}
	return "", fmt.Errorf("unsupported font style %q: use normal, italic or oblique", s)
}

// TextAlignment is a horizontal text alignment inside the content rect.
type TextAlignment uint8

const (
	AlignLeft TextAlignment = iota
	AlignCenter
	AlignRight
)

// ParseTextAlignment parses left, center or right (case-insensitive).
func ParseTextAlignment(s string) (TextAlignment, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "left":
		return AlignLeft, nil
	case "center":
		return AlignCenter, nil
	case "right":
		return AlignRight, nil
	}
	return AlignLeft, fmt.Errorf("unsupported text alignment %q: use left, center or right", s)
}

// TextDecoration is a line drawn with the text.
type TextDecoration uint8

const (
	DecorationNone TextDecoration = iota
	DecorationUnderline
	DecorationLineThrough
)

// ParseTextDecoration parses none, underline or line-through
// (case-insensitive).
func ParseTextDecoration(s string) (TextDecoration, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "none":
		return DecorationNone, nil
	case "underline":
		return DecorationUnderline, nil
	case "line-through":
		return DecorationLineThrough, nil
	}
	return DecorationNone, fmt.Errorf("unsupported text decoration %q: use none, underline or line-through", s)
}

// ParsePadding parses one to four whitespace-separated dimensions. The
// CSS shorthand expansion into individual sides is left to the consumer.
func ParsePadding(s string) ([]Dimension, error) {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return nil, fmt.Errorf("padding requires at least one value")
	}
	if len(fields) > 4 {
		return nil, fmt.Errorf("padding accepts at most four values, got %d", len(fields))
	}
	dims := make([]Dimension, len(fields))
	for i, f := range fields {
		d, err := ParseDimension(f)
		if err != nil {
			return nil, fmt.Errorf("invalid padding value %q: %v", f, err)
		}
		dims[i] = d
	}
	return dims, nil
}

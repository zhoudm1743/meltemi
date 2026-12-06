package gl

import (
	"math"

	gogl "github.com/go-gl/gl/v3.3-core/gl"

	"github.com/zhoudm1743/meltemi/internal/render"
)

const roundedCornerSegments = 8

// DrawRoundedRect draws a filled rounded rectangle in logical coordinates.
// The existing rectangle program and buffers keep rectangle and text drawing
// isolated from one another; Begin has already made the target context current.
func (r *Renderer) DrawRoundedRect(rect render.Rect, color render.Color, radius float64) {
	if r.skip {
		return
	}
	vertices := roundedRectVertices(rect, color, radius)
	if vertices == nil {
		r.DrawRect(rect, color)
		return
	}
	r.drawVertices(vertices)
}

// DrawRoundedBorder draws only the ring between the outer and inner contours.
// It never fills the background, so border and background alpha compose independently.
func (r *Renderer) DrawRoundedBorder(rect render.Rect, color render.Color, radius, width float64) {
	if r.skip {
		return
	}
	r.drawVertices(roundedBorderVertices(rect, color, radius, width))
}

// DrawRoundedBorderStyled draws the border ring with the given stroke
// pattern. Solid strokes the whole contour; dashed and dotted walk the
// contour's arc length and emit only the "on" windows, so the pattern flows
// continuously across corners and along long edges.
func (r *Renderer) DrawRoundedBorderStyled(rect render.Rect, color render.Color, radius, width float64, style render.BorderStyle) {
	if r.skip {
		return
	}
	if style == render.BorderSolid {
		r.DrawRoundedBorder(rect, color, radius, width)
		return
	}
	r.drawVertices(styledBorderVertices(rect, color, radius, width, style))
}

func (r *Renderer) drawVertices(vertices []float32) {
	if len(vertices) == 0 {
		return
	}
	gogl.UseProgram(r.program)
	gogl.BindVertexArray(r.vao)
	gogl.BindBuffer(gogl.ARRAY_BUFFER, r.vbo)
	gogl.BufferData(gogl.ARRAY_BUFFER, len(vertices)*4, gogl.Ptr(vertices), gogl.DYNAMIC_DRAW)
	gogl.DrawArrays(gogl.TRIANGLES, 0, int32(len(vertices)/6))
}

func clampRoundedRadius(rect render.Rect, radius float64) float64 {
	limit := min(rect.Width, rect.Height) / 2
	if math.IsNaN(radius) || math.IsNaN(limit) || limit <= 0 || radius <= 0 {
		return 0
	}
	return min(radius, limit)
}

func clampRoundedBorderWidth(rect render.Rect, width float64) float64 {
	limit := min(rect.Width, rect.Height) / 2
	if math.IsNaN(width) || math.IsNaN(limit) || limit <= 0 || width <= 0 {
		return 0
	}
	return min(width, limit)
}

func roundedContour(rect render.Rect, radius float64, segmented bool) [][2]float32 {
	radius = clampRoundedRadius(rect, radius)
	x0, y0 := rect.X, rect.Y
	x1, y1 := rect.X+rect.Width, rect.Y+rect.Height
	if radius == 0 && !segmented {
		return [][2]float32{{float32(x1), float32(y0)}, {float32(x1), float32(y1)}, {float32(x0), float32(y1)}, {float32(x0), float32(y0)}}
	}
	corners := []struct {
		x, y, startAngle float64
	}{
		{x: x1 - radius, y: y0 + radius, startAngle: -math.Pi / 2},
		{x: x1 - radius, y: y1 - radius, startAngle: 0},
		{x: x0 + radius, y: y1 - radius, startAngle: math.Pi / 2},
		{x: x0 + radius, y: y0 + radius, startAngle: math.Pi},
	}
	outline := make([][2]float32, 0, 4*(roundedCornerSegments+1))
	for _, corner := range corners {
		for segment := 0; segment <= roundedCornerSegments; segment++ {
			angle := corner.startAngle + float64(segment)*(math.Pi/2)/roundedCornerSegments
			outline = append(outline, [2]float32{
				float32(corner.x + radius*math.Cos(angle)),
				float32(corner.y + radius*math.Sin(angle)),
			})
		}
	}
	return outline
}

func roundedRectVertices(rect render.Rect, color render.Color, radius float64) []float32 {
	radius = clampRoundedRadius(rect, radius)
	if radius == 0 {
		return nil
	}
	outline := roundedContour(rect, radius, true)
	center := [2]float32{float32(rect.X + rect.Width/2), float32(rect.Y + rect.Height/2)}
	vertices := make([]float32, 0, len(outline)*3*6)
	appendVertex := func(point [2]float32) {
		vertices = append(vertices, point[0], point[1], color.R, color.G, color.B, color.A)
	}
	for index, point := range outline {
		next := outline[(index+1)%len(outline)]
		appendVertex(center)
		appendVertex(point)
		appendVertex(next)
	}
	return vertices
}

func roundedBorderVertices(rect render.Rect, color render.Color, radius, width float64) []float32 {
	width = clampRoundedBorderWidth(rect, width)
	if width == 0 {
		return nil
	}
	radius = clampRoundedRadius(rect, radius)
	outer, inner := borderContours(rect, radius, width)
	vertices := make([]float32, 0, len(outer)*2*3*6)
	appendVertex := func(point [2]float32) {
		vertices = append(vertices, point[0], point[1], color.R, color.G, color.B, color.A)
	}
	for index := range outer {
		next := (index + 1) % len(outer)
		appendVertex(outer[index])
		appendVertex(outer[next])
		appendVertex(inner[next])
		appendVertex(outer[index])
		appendVertex(inner[next])
		appendVertex(inner[index])
	}
	return vertices
}

// borderContours builds the outer and inner rings the border stroking walks.
func borderContours(rect render.Rect, radius, width float64) ([][2]float32, [][2]float32) {
	innerRect := render.Rect{
		X:      rect.X + width,
		Y:      rect.Y + width,
		Width:  max(0, rect.Width-2*width),
		Height: max(0, rect.Height-2*width),
	}
	segmented := radius > 0
	outer := roundedContour(rect, radius, segmented)
	inner := roundedContour(innerRect, max(0, radius-width), segmented)
	return outer, inner
}

// styledBorderVertices strokes the border ring with a dash pattern: the
// contour is walked by arc length, and only the on-length windows emit a
// quad between the outer and inner contours. The pattern continues across
// segment and corner boundaries so dashes stay evenly spaced on long edges.
func styledBorderVertices(rect render.Rect, color render.Color, radius, width float64, style render.BorderStyle) []float32 {
	width = clampRoundedBorderWidth(rect, width)
	if width == 0 {
		return nil
	}
	radius = clampRoundedRadius(rect, radius)
	outer, inner := borderContours(rect, radius, width)
	on, off := borderDashPattern(style, width)
	period := on + off
	vertices := make([]float32, 0, len(outer)*3*6)
	appendVertex := func(point [2]float32) {
		vertices = append(vertices, point[0], point[1], color.R, color.G, color.B, color.A)
	}
	lerp := func(a, b [2]float32, t float64) [2]float32 {
		return [2]float32{
			a[0] + float32((float64(b[0]-a[0]))*t),
			a[1] + float32((float64(b[1]-a[1]))*t),
		}
	}
	distance := 0.0 // arc length from the contour start
	for index := range outer {
		next := (index + 1) % len(outer)
		outerA, outerB := outer[index], outer[next]
		innerA, innerB := inner[index], inner[next]
		length := math.Hypot(float64(outerB[0]-outerA[0]), float64(outerB[1]-outerA[1]))
		if length == 0 {
			continue
		}
		consumed := 0.0
		for consumed < length {
			position := math.Mod(distance+consumed, period)
			piece := length - consumed
			if position < on {
				piece = math.Min(on-position, piece)
				t0 := consumed / length
				t1 := (consumed + piece) / length
				appendVertex(lerp(outerA, outerB, t0))
				appendVertex(lerp(outerA, outerB, t1))
				appendVertex(lerp(innerA, innerB, t1))
				appendVertex(lerp(outerA, outerB, t0))
				appendVertex(lerp(innerA, innerB, t1))
				appendVertex(lerp(innerA, innerB, t0))
			} else {
				piece = math.Min(period-position, piece)
			}
			consumed += piece
		}
		distance += length
	}
	return vertices
}

// borderDashPattern returns the on and off lengths of the stroke pattern.
// Dashes are roughly three widths on, two off; dots one width on, one off,
// each floored so a hairline border still shows a visible rhythm.
func borderDashPattern(style render.BorderStyle, width float64) (on, off float64) {
	if style == render.BorderDotted {
		on = math.Max(width, 1)
		off = math.Max(width, 1)
		return on, off
	}
	on = math.Max(3*width, 4)
	off = math.Max(2*width, 2)
	return on, off
}

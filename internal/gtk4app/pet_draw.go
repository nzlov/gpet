package gtk4app

/*
#cgo pkg-config: gtk4
#include <gtk/gtk.h>
#include <pango/pangocairo.h>
#include <stdlib.h>
*/
import "C"

import (
	"math"
	"strings"
	"unsafe"
)

func setRGBA(cr *C.cairo_t, rgba [4]float64) {
	C.cairo_set_source_rgba(cr, C.double(rgba[0]), C.double(rgba[1]), C.double(rgba[2]), C.double(rgba[3]))
}

func drawShadow(cr *C.cairo_t, cx, cy, rx, ry float64) {
	C.cairo_save(cr)
	C.cairo_translate(cr, C.double(cx), C.double(cy))
	C.cairo_scale(cr, C.double(rx), C.double(ry))
	C.cairo_arc(cr, 0, 0, 1, 0, C.double(math.Pi*2))
	C.cairo_restore(cr)
	setRGBA(cr, [4]float64{0.05, 0.07, 0.08, 0.20})
	C.cairo_fill(cr)
}

func drawTail(cr *C.cairo_t, cx, cy, radius, phase float64) {
	wag := math.Sin(phase*1.7) * radius * 0.32
	setRGBA(cr, [4]float64{0.95, 0.71, 0.45, 1})
	C.cairo_arc(cr, C.double(cx+wag), C.double(cy), C.double(radius), 0, C.double(math.Pi*2))
	C.cairo_fill(cr)

	setRGBA(cr, [4]float64{0.82, 0.46, 0.31, 1})
	C.cairo_arc(cr, C.double(cx+wag+radius*0.2), C.double(cy-radius*0.08), C.double(radius*0.42), 0, C.double(math.Pi*2))
	C.cairo_fill(cr)
}

func drawEar(cr *C.cairo_t, cx, cy, radius, phase float64) {
	lift := math.Sin(phase*1.3) * radius * 0.1
	setRGBA(cr, [4]float64{0.95, 0.71, 0.45, 1})
	C.cairo_arc(cr, C.double(cx), C.double(cy+lift), C.double(radius), 0, C.double(math.Pi*2))
	C.cairo_fill_preserve(cr)
	C.cairo_set_line_width(cr, C.double(radius*0.1))
	setRGBA(cr, [4]float64{0.76, 0.42, 0.28, 1})
	C.cairo_stroke(cr)
}

func drawBody(cr *C.cairo_t, cx, cy, radius, squash float64, palette [3][4]float64) {
	pattern := C.cairo_pattern_create_linear(C.double(cx-radius), C.double(cy-radius), C.double(cx+radius), C.double(cy+radius))
	C.cairo_pattern_add_color_stop_rgba(pattern, 0, C.double(palette[0][0]), C.double(palette[0][1]), C.double(palette[0][2]), C.double(palette[0][3]))
	C.cairo_pattern_add_color_stop_rgba(pattern, 0.55, C.double(palette[1][0]), C.double(palette[1][1]), C.double(palette[1][2]), C.double(palette[1][3]))
	C.cairo_pattern_add_color_stop_rgba(pattern, 1, C.double(palette[2][0]), C.double(palette[2][1]), C.double(palette[2][2]), C.double(palette[2][3]))

	C.cairo_save(cr)
	C.cairo_translate(cr, C.double(cx), C.double(cy))
	C.cairo_scale(cr, C.double(radius*(1+squash*0.08)), C.double(radius*(1-squash*0.10)))
	C.cairo_arc(cr, 0, 0, 1, 0, C.double(math.Pi*2))
	C.cairo_restore(cr)

	C.cairo_set_source(cr, pattern)
	C.cairo_fill_preserve(cr)
	C.cairo_pattern_destroy(pattern)

	C.cairo_set_line_width(cr, C.double(radius*0.06))
	setRGBA(cr, [4]float64{0.70, 0.38, 0.26, 1})
	C.cairo_stroke(cr)
}

func drawFace(cr *C.cairo_t, cx, cy, radius, squash float64) {
	eyeY := cy - radius*0.12 + squash*radius*0.05
	eyeDX := radius * 0.34
	eyeR := radius * 0.07

	setRGBA(cr, [4]float64{0.11, 0.12, 0.13, 1})
	C.cairo_arc(cr, C.double(cx-eyeDX), C.double(eyeY), C.double(eyeR), 0, C.double(math.Pi*2))
	C.cairo_fill(cr)
	C.cairo_arc(cr, C.double(cx+eyeDX), C.double(eyeY), C.double(eyeR), 0, C.double(math.Pi*2))
	C.cairo_fill(cr)

	C.cairo_set_line_width(cr, C.double(radius*0.035))
	setRGBA(cr, [4]float64{0.40, 0.20, 0.17, 1})
	C.cairo_arc(cr, C.double(cx), C.double(cy+radius*0.11), C.double(radius*0.18), C.double(0.14*math.Pi), C.double(0.86*math.Pi))
	C.cairo_stroke(cr)
}

func drawBubble(cr *C.cairo_t, canvasWidth, petTop, cx float64, text string, bg [4]float64) {
	const (
		minWidth      = 136.0
		maxWidthInset = 24.0
		paddingX      = 18.0
		paddingTop    = 14.0
		paddingBottom = 14.0
		radius        = 16.0
		maxLines      = 3
		topInset      = 18.0
		bubbleGap     = 28.0
	)

	fontTop, lineHeight := bubbleFontMetrics(cr)
	maxTextWidth := math.Max(72, canvasWidth-maxWidthInset-paddingX*2)
	lines, textWidth := wrapBubbleText(cr, text, maxTextWidth, maxLines)
	width := math.Max(minWidth, textWidth+paddingX*2)
	if width > canvasWidth-maxWidthInset {
		width = canvasWidth - maxWidthInset
	}
	height := paddingTop + paddingBottom + lineHeight*float64(len(lines))
	left := cx - width*0.5
	if left < maxWidthInset*0.5 {
		left = maxWidthInset * 0.5
	}
	if right := left + width; right > canvasWidth-maxWidthInset*0.5 {
		left -= right - (canvasWidth - maxWidthInset*0.5)
	}
	y := petTop - height - bubbleGap
	if y < topInset {
		y = topInset
	}

	C.cairo_new_sub_path(cr)
	C.cairo_arc(cr, C.double(left+width-radius), C.double(y+radius), C.double(radius), C.double(-math.Pi/2), 0)
	C.cairo_arc(cr, C.double(left+width-radius), C.double(y+height-radius), C.double(radius), 0, C.double(math.Pi/2))
	C.cairo_arc(cr, C.double(left+radius), C.double(y+height-radius), C.double(radius), C.double(math.Pi/2), C.double(math.Pi))
	C.cairo_arc(cr, C.double(left+radius), C.double(y+radius), C.double(radius), C.double(math.Pi), C.double(math.Pi*1.5))
	C.cairo_close_path(cr)
	setRGBA(cr, bg)
	C.cairo_fill_preserve(cr)
	setRGBA(cr, [4]float64{0.18, 0.21, 0.18, 0.12})
	C.cairo_set_line_width(cr, 1)
	C.cairo_stroke(cr)

	setRGBA(cr, [4]float64{0.10, 0.16, 0.22, 0.90})
	textY := y + paddingTop - fontTop
	for _, line := range lines {
		layoutText(cr, left+paddingX, textY, line)
		textY += lineHeight
	}
}

func drawPressFeedback(cr *C.cairo_t, x, y, progress float64) {
	alpha := 0.42 * progress
	radius := 18 + (1-progress)*42
	C.cairo_set_line_width(cr, C.double(2+progress))
	setRGBA(cr, [4]float64{0.18, 0.58, 0.74, alpha})
	C.cairo_arc(cr, C.double(x), C.double(y), C.double(radius), 0, C.double(math.Pi*2))
	C.cairo_stroke(cr)
}

func layoutText(cr *C.cairo_t, x, y float64, text string) {
	C.cairo_move_to(cr, C.double(x), C.double(y))
	layout := newBubbleLayout(cr, text)
	defer C.g_object_unref(C.gpointer(layout))
	C.pango_cairo_show_layout(cr, layout)
}

func bubbleFontMetrics(cr *C.cairo_t) (top float64, lineHeight float64) {
	layout := newBubbleLayout(cr, "Ag")
	defer C.g_object_unref(C.gpointer(layout))
	var inkRect C.PangoRectangle
	var logicalRect C.PangoRectangle
	C.pango_layout_get_pixel_extents(layout, &inkRect, &logicalRect)
	if logicalRect.height <= 0 {
		return 0, 18
	}
	return float64(logicalRect.y), float64(logicalRect.height)
}

func newBubbleLayout(cr *C.cairo_t, text string) *C.PangoLayout {
	layout := C.pango_cairo_create_layout(cr)
	font := C.pango_font_description_from_string(cString("Sans Bold 15"))
	defer C.pango_font_description_free(font)
	C.pango_layout_set_font_description(layout, font)

	cText := C.CString(text)
	defer C.free(unsafe.Pointer(cText))
	C.pango_layout_set_text(layout, cText, -1)
	return layout
}

func wrapBubbleText(cr *C.cairo_t, text string, maxWidth float64, maxLines int) ([]string, float64) {
	paragraphs := strings.Split(strings.TrimSpace(text), "\n")
	if len(paragraphs) == 0 {
		return []string{""}, 0
	}

	var lines []string
	for _, paragraph := range paragraphs {
		if paragraph == "" {
			lines = append(lines, "")
			continue
		}
		lines = append(lines, wrapBubbleParagraph(cr, paragraph, maxWidth)...)
	}
	if len(lines) == 0 {
		lines = []string{""}
	}
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		lines[maxLines-1] = fitBubbleLine(cr, lines[maxLines-1], maxWidth, true)
	}

	maxLineWidth := 0.0
	for i := range lines {
		lines[i] = fitBubbleLine(cr, lines[i], maxWidth, false)
		if w := bubbleTextWidth(cr, lines[i]); w > maxLineWidth {
			maxLineWidth = w
		}
	}
	return lines, maxLineWidth
}

func wrapBubbleParagraph(cr *C.cairo_t, text string, maxWidth float64) []string {
	runes := []rune(text)
	lines := make([]string, 0, 2)
	start := 0
	for start < len(runes) {
		end := start + 1
		for end <= len(runes) {
			candidate := string(runes[start:end])
			if bubbleTextWidth(cr, candidate) > maxWidth {
				if end == start+1 {
					lines = append(lines, candidate)
					start = end
				} else {
					lines = append(lines, string(runes[start:end-1]))
					start = end - 1
				}
				break
			}
			if end == len(runes) {
				lines = append(lines, candidate)
				start = end
				break
			}
			end++
		}
	}
	return lines
}

func fitBubbleLine(cr *C.cairo_t, text string, maxWidth float64, ellipsis bool) string {
	if !ellipsis && bubbleTextWidth(cr, text) <= maxWidth {
		return text
	}
	suffix := ""
	if ellipsis {
		suffix = "..."
	}
	runes := []rune(text)
	for len(runes) > 0 {
		candidate := string(runes) + suffix
		if bubbleTextWidth(cr, candidate) <= maxWidth {
			return candidate
		}
		runes = runes[:len(runes)-1]
	}
	return suffix
}

func bubbleTextWidth(cr *C.cairo_t, text string) float64 {
	if text == "" {
		return 0
	}
	layout := newBubbleLayout(cr, text)
	defer C.g_object_unref(C.gpointer(layout))
	var width, height C.int
	C.pango_layout_get_pixel_size(layout, &width, &height)
	return float64(width)
}

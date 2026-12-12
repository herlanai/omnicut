package main

import ui "github.com/herlanai/omnigo/omniui/baseui"

type dividerDrag struct {
	id              string
	origin, initial float64
}

func (e *editor) workbench(height float64) *ui.Element {
	const minLibrary, minInspector, minPreview = 224, 268, 384
	if e.libraryWidth == 0 {
		e.libraryWidth, e.inspectorWidth = 336, 316
	}
	width := e.viewportWidth
	if width == 0 {
		width = 1220
	}
	// Keep the chat pane stationary when the media library is toggled.
	space := width - 2*workspacePadding - 2*workspaceGap - minPreview
	left := max(minLibrary, min(e.libraryWidth, space-minInspector))
	right := max(minInspector, min(e.inspectorWidth, space-left))
	var panes []*ui.Element
	if !e.libraryCollapsed {
		panes = append(panes, e.library().Width(left).Height(height), e.divider("library-split/divider", "调整素材区宽度", height, false, &e.libraryWidth, left, minLibrary, space-right, 1))
	}
	panes = append(panes, e.preview().Grow(1).Height(height))
	if !e.rightHidden {
		panes = append(panes, e.divider("inspector-split/divider", "调整侧栏宽度", height, false, &e.inspectorWidth, right, minInspector, space-left, -1), e.inspector().Width(right).Height(height))
	}
	return ui.Row("workbench", panes...).Height(height).Gap(0)
}

func (e *editor) divider(id, label string, length float64, verticalMotion bool, size *float64, current, low, high, direction float64) *ui.Element {
	set := func(v float64) { *size = max(low, min(high, v)) }
	element := ui.Canvas(id, label, nil).Role("separator")
	before, after := "Left", "Right"
	coordinate := func(ev ui.PointerEvent) float64 { return ev.X }
	if verticalMotion {
		element.Height(workspaceGap).Cursor("resize-ns")
		before, after = "Up", "Down"
		coordinate = func(ev ui.PointerEvent) float64 { return ev.Y }
	} else {
		element.Width(workspaceGap).Height(length).Cursor("resize-ew")
	}
	return element.WithSurfacePainter(func(p *ui.Painter, s ui.SurfaceAppearance) bool {
		if s.Hovered || (e.dividerDrag != nil && e.dividerDrag.id == id) {
			r := s.Bounds
			w, h := 2.0, 28.0
			if verticalMotion {
				w, h = h, w
			}
			p.Fill(ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)/2, W: w, H: h}, accent, 1)
		}
		return true
	}, false).
		OnPointer(func(ev ui.PointerEvent, _ ui.Rect) {
			switch ev.Kind {
			case "down":
				e.dividerDrag = &dividerDrag{id, coordinate(ev), current}
			case "move", "up", "cancel":
				d := e.dividerDrag
				if d == nil || d.id != id {
					return
				}
				if ev.Kind == "cancel" {
					set(d.initial)
				} else {
					set(d.initial + direction*(coordinate(ev)-d.origin))
				}
				if ev.Kind != "move" {
					e.dividerDrag = nil
				}
			}
		}).OnKey(func(ev ui.KeyEvent) bool {
		if ev.Up {
			return false
		}
		switch ev.Key {
		case before:
			set(current - 16*direction)
		case after:
			set(current + 16*direction)
		case "Home":
			if direction > 0 {
				set(low)
			} else {
				set(high)
			}
		case "End":
			if direction > 0 {
				set(high)
			} else {
				set(low)
			}
		default:
			return false
		}
		return true
	})
}

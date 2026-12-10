package main

import ui "github.com/herlanai/omnigo/omniui/baseui"

type dividerDrag struct {
	id         string
	x, initial float64
}

func (e *editor) workbench(height float64) *ui.Element {
	const minLibrary, minInspector, minPreview = 224, 144, 384
	if e.libraryWidth == 0 {
		e.libraryWidth, e.inspectorWidth = 350, 174
	}
	width := e.viewportWidth
	if width == 0 {
		width = 1220
	}
	space := width - 2*workspacePadding - workspaceGap - minPreview
	left := 0.0
	var panes []*ui.Element
	if !e.libraryCollapsed {
		space -= workspaceGap
		left = max(minLibrary, min(e.libraryWidth, space-minInspector))
	}
	right := max(minInspector, min(e.inspectorWidth, space-left))
	if !e.libraryCollapsed {
		panes = append(panes, e.library().Width(left).Height(height), e.divider("library-split/divider", "调整素材区宽度", height, &e.libraryWidth, left, minLibrary, space-right, 1))
	}
	panes = append(panes, e.preview().Grow(1).Height(height), e.divider("inspector-split/divider", "调整属性区宽度", height, &e.inspectorWidth, right, minInspector, space-left, -1), e.inspector().Width(right).Height(height))
	return ui.Row("workbench", panes...).Height(height).Gap(0)
}

func (e *editor) divider(id, label string, height float64, width *float64, current, low, high, direction float64) *ui.Element {
	set := func(v float64) { *width = max(low, min(high, v)) }
	return ui.Canvas(id, label, nil).Width(workspaceGap).Height(height).Role("separator").Cursor("resize-ew").
		WithSurfacePainter(func(p *ui.Painter, s ui.SurfaceAppearance) bool {
			if s.Hovered || (e.dividerDrag != nil && e.dividerDrag.id == id) {
				r := s.Bounds
				p.Fill(ui.Rect{X: r.X + (r.W-2)/2, Y: r.Y + (r.H-28)/2, W: 2, H: 28}, accent, 1)
			}
			return true
		}, false).
		OnPointer(func(ev ui.PointerEvent, _ ui.Rect) {
			switch ev.Kind {
			case "down":
				e.dividerDrag = &dividerDrag{id, ev.X, current}
			case "move", "up", "cancel":
				d := e.dividerDrag
				if d == nil || d.id != id {
					return
				}
				if ev.Kind == "cancel" {
					set(d.initial)
				} else {
					set(d.initial + direction*(ev.X-d.x))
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
		case "Left":
			set(current - 16*direction)
		case "Right":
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

//go:build windows

package desktop

import "github.com/wailsapp/wails/v3/pkg/application"

func fitBounds(saved application.Rect, screens []*application.Screen) application.Rect {
	if len(screens) == 0 {
		if saved.Width < 960 || saved.Height < 640 {
			return application.Rect{Width: 1280, Height: 800}
		}
		return saved
	}
	chosen := screens[0]
	best := 0
	for _, screen := range screens {
		area := saved.Intersect(screen.WorkArea)
		score := area.Width * area.Height
		if score > best {
			best = score
			chosen = screen
		}
		if best == 0 && screen.IsPrimary {
			chosen = screen
		}
	}
	w := chosen.WorkArea
	if saved.Width < 960 || saved.Height < 640 {
		saved.Width = min(1280, w.Width)
		saved.Height = min(800, w.Height)
		saved.X = w.X + (w.Width-saved.Width)/2
		saved.Y = w.Y + (w.Height-saved.Height)/2
	}
	saved.Width = min(max(960, saved.Width), w.Width)
	saved.Height = min(max(640, saved.Height), w.Height)
	saved.X = max(w.X, min(saved.X, w.X+w.Width-saved.Width))
	saved.Y = max(w.Y, min(saved.Y, w.Y+w.Height-saved.Height))
	return saved
}

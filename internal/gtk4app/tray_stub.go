//go:build !linux || !cgo

package gtk4app

type trayHandle struct{}

func newTrayHandle(_ *DesktopHost) *trayHandle { return nil }
func (t *trayHandle) Close()                    {}

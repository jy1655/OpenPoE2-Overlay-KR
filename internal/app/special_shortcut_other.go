//go:build !windows

package app

func (s *AppService) registerShortcut(key string, fn func()) error {
	return s.app.GlobalShortcut.Register(key, fn)
}
func (s *AppService) unregisterShortcut(key string) {
	if s.app.GlobalShortcut.IsRegistered(key) {
		_ = s.app.GlobalShortcut.Unregister(key)
	}
}

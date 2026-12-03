//go:build !darwin && !windows

package helper

// Yalnız geliştirme ve CI: pencere gizlenmez.
func platformConceal(int, func()) func(show bool) { return func(bool) {} }

func openUserBrowser(string, string) bool { return false }

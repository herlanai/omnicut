//go:build !darwin

package main

type projectMenu struct{}

func installProjectMenu(statusMenuState, func(string)) (*projectMenu, error) {
	return &projectMenu{}, nil
}
func (*projectMenu) update(statusMenuState) {}
func (*projectMenu) close()                 {}

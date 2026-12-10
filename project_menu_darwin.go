package main

import (
	"sync"

	"github.com/ebitengine/purego/objc"
)

// AppKit keeps menu targets weak. Each editor owns its target and releases it
// after detaching its menu on the UI thread.
type projectMenu struct {
	menu, target objc.ID
	divider      objc.ID
	entries      []objc.ID
}

var menuClass = sync.OnceValues(func() (objc.Class, error) {
	return objc.RegisterClass("OmnicutProjectMenuActions", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{{
		Cmd: objc.RegisterName("choose:"), Fn: func(target objc.ID, _ objc.SEL, sender objc.ID) {
			if action := menuActions[target]; action != nil {
				action(int(sender.Send(objc.RegisterName("tag"))))
			}
		},
	}, {
		Cmd: objc.RegisterName("validateMenuItem:"), Fn: func(_ objc.ID, _ objc.SEL, sender objc.ID) bool {
			return sender.Send(objc.RegisterName("isEnabled")) != 0
		},
	}})
})
var menuActions = map[objc.ID]func(int){}

func installProjectMenu(state statusMenuState, dispatch func(string)) (*projectMenu, error) {
	class, err := menuClass()
	if err != nil {
		return nil, err
	}
	sel := objc.RegisterName
	str := func(s string) objc.ID {
		return objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), s)
	}
	app := objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication"))
	menu := objc.ID(objc.GetClass("NSMenu"))
	bar := app.Send(sel("mainMenu"))
	if bar == 0 {
		bar = menu.Send(sel("new"))
		app.Send(sel("setMainMenu:"), bar)
		bar.Send(sel("release"))
	}
	var heading objc.ID
	if bar.Send(sel("numberOfItems")) > 0 {
		heading = bar.Send(sel("itemAtIndex:"), int64(0))
	} else {
		heading = bar.Send(sel("addItemWithTitle:action:keyEquivalent:"), str(appName), objc.SEL(0), str(""))
	}
	sub := heading.Send(sel("submenu"))
	if sub == 0 {
		sub = menu.Send(sel("alloc")).Send(sel("initWithTitle:"), str(appName))
		sub.Send(sel("addItemWithTitle:action:keyEquivalent:"), str("退出 omnicut"), sel("terminate:"), str("q"))
		heading.Send(sel("setSubmenu:"), sub)
		sub.Send(sel("release"))
	}
	m := &projectMenu{menu: sub, target: objc.ID(class).Send(sel("new"))}
	separator := func(index int) objc.ID {
		item := objc.ID(objc.GetClass("NSMenuItem")).Send(sel("separatorItem"))
		sub.Send(sel("insertItem:atIndex:"), item, int64(index))
		return item
	}
	entries := state.items()
	menuActions[m.target] = func(i int) {
		if i >= 0 && i < len(entries) && !entries[i].Separator {
			dispatch(entries[i].ID)
		}
	}
	keys := map[string]string{"new-project": "n", "open-project": "o", "save-project": "s"}
	for i, item := range entries {
		if item.Separator {
			m.entries = append(m.entries, separator(i))
			continue
		}
		native := sub.Send(sel("insertItemWithTitle:action:keyEquivalent:atIndex:"), str(item.Label), sel("choose:"), str(keys[item.ID]), int64(i))
		native.Send(sel("setTag:"), int64(i))
		native.Send(sel("setTarget:"), m.target)
		m.entries = append(m.entries, native)
	}
	m.divider = separator(len(entries))
	m.update(state)
	return m, nil
}

func (m *projectMenu) update(state statusMenuState) {
	for i, item := range state.items() {
		if !item.Separator {
			m.entries[i].Send(objc.RegisterName("setEnabled:"), !item.Disabled)
		}
	}
}

func (m *projectMenu) close() {
	for _, item := range m.entries {
		m.menu.Send(objc.RegisterName("removeItem:"), item)
	}
	m.menu.Send(objc.RegisterName("removeItem:"), m.divider)
	delete(menuActions, m.target)
	m.target.Send(objc.RegisterName("release"))
}

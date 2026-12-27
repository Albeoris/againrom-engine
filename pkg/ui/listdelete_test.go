package ui

import "testing"

func TestListDeleteHintLastsOneListing(t *testing.T) {
	for _, page := range []string{"save", "load"} {
		t.Run(page, func(t *testing.T) {
			var a *App
			checks, prepared := 0, 0
			allowed := true
			can := func(name string) bool {
				checks++
				return allowed
			}
			prepare := func(name string) (func() error, error) {
				prepared++
				return func() error { return nil }, nil
			}
			if page == "save" {
				a, _, _ = saveChooserStyleApp(t, 2)
				seams := a.flow.saveDialogSeams
				seams.CanDelete = func(dir, name string) bool { return can(name) }
				seams.PrepareDelete = func(dir, name string) (func() error, error) { return prepare(name) }
				a.SetSaveDialogSeams(seams)
			} else {
				a, _ = loadScrollApp(t, 2)
				a.SetSaveDelete(can, prepare)
			}
			f := a.flow
			selectRow := func(index int) pageView {
				v, ok := f.openPage()
				if !ok || !v.list.Select(v.first()+index) {
					t.Fatalf("cannot select row %d", index)
				}
				return v
			}
			v := selectRow(0)
			for range 10 {
				if f.controlDisabled(v, saveDeleteControl) {
					t.Fatal("selected save should allow Delete")
				}
			}
			if checks != 1 {
				t.Fatalf("unchanged row queried %d times", checks)
			}
			allowed = false
			if f.canDeletePage(selectRow(1)) {
				t.Fatal("another row reused the first row's answer")
			}
			v = selectRow(0)
			f.confirmDeletePage(v)
			if prepared != 0 || v.confirming() || f.canDeletePage(v) {
				t.Fatal("a stale hint authorized deletion or stayed enabled after refusal")
			}
			allowed = true
			f.refreshPage(v)
			v = selectRow(0)
			if !f.canDeletePage(v) {
				t.Fatal("new listing retained a stale refusal")
			}
			f.confirmDeletePage(v)
			if prepared != 1 || !v.confirming() {
				t.Fatal("fresh permission did not reach confirmation")
			}
		})
	}
}

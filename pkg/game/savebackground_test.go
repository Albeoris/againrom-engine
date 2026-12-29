package game

import (
	"bytes"
	"os"
	"testing"

	"againrom/pkg/ui"
)

func TestDialogWorkerWritesCapturedSave(t *testing.T) {
	for _, onMap := range []bool{false, true} {
		f := currentTrainingCity(t)
		if onMap {
			f = currentPoolFixtureFront(t, 91, 92)
			app := f.App("save worker")
			if err := app.OpenMission(f.MissionOpener(10)); err != nil {
				t.Fatal(err)
			}
		}
		dir := t.TempDir()
		seams := f.SaveDialogSeams(SaveStore{Dir: dir}, OriginalStore{})
		req := ui.SaveRequest{OnMap: onMap, Name: "slot.sav", Label: "slot", Format: ui.SaveSAV, Directory: dir}
		write := func(prepared ui.PreparedSave, overwrite bool) []byte {
			t.Helper()
			paths, err := prepared.Commit(overwrite)
			if err != nil || len(paths) != 1 {
				t.Fatal(paths, err)
			}
			raw, err := os.ReadFile(paths[0])
			if err != nil {
				t.Fatal(err)
			}
			return raw
		}
		first, err := seams.Prepare(req)
		if err != nil {
			t.Fatal(err)
		}
		want := write(first, false)
		work, err := seams.Begin(req)
		if err != nil {
			t.Fatal(err)
		}
		if onMap {
			f.live.tick()
		}
		next, err := work()
		if err != nil || len(next.Existing) != 1 {
			t.Fatal(next.Existing, err)
		}
		if !bytes.Equal(write(next, true), want) {
			t.Fatalf("worker changed captured bytes onMap=%t", onMap)
		}
	}
}

func TestDialogWorkerChecksTheDisplayedRow(t *testing.T) {
	f := currentTrainingCity(t)
	dir := t.TempDir()
	seams := f.SaveDialogSeams(SaveStore{Dir: dir}, OriginalStore{})
	req := ui.SaveRequest{Directory: dir, Name: "slot.sav", Format: ui.SaveSAV}
	list := func() {
		t.Helper()
		if rows, err := seams.List(dir); err != nil || len(rows.Entries) != 1 {
			t.Fatal("expected one listed save", rows, err)
		}
	}
	writeScanSave(t, dir, req.Name, labelledSave(3, "First"), 0)
	list()
	writeScanSave(t, dir, req.Name, labelledSave(3, "Second"), 0)
	seams.Warm(dir)
	work, err := seams.Begin(req)
	if err != nil {
		t.Fatal(err)
	}
	list()
	if _, err := work(); err == nil || err.Error() != f.Words.Engine.Text("save.refused.changed") {
		t.Fatal("a later scan replaced the displayed save", err)
	}
}

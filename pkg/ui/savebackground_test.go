package ui

import (
	"errors"
	"testing"
	"time"
)

func TestSaveDialogBackgroundPreparation(t *testing.T) {
	for _, outcome := range []string{"overwrite", "cancel", "failure", "create", "exit", "exit-overwrite"} {
		t.Run(outcome, func(t *testing.T) {
			a := newSaveDialogApp(t, &saveDialogSpy{}, ScreenTown)
			if err := a.HeadlessSaveEdit("", "slot", SaveSAV); err != nil {
				t.Fatal(err)
			}
			release := make(chan struct{})
			starts, commits := 0, 0
			seams := &a.flow.saveDialogSeams
			seams.List = nil
			seams.Begin = func(r SaveRequest) (SavePreparation, error) {
				starts++
				return func() (PreparedSave, error) {
					<-release
					if outcome == "failure" {
						return PreparedSave{}, errors.New("save unavailable")
					}
					prepared := PreparedSave{Paths: []string{r.Name}, Commit: func(overwrite bool) ([]string, error) {
						if overwrite != (outcome == "overwrite") {
							t.Errorf("unexpected overwrite %t", overwrite)
						}
						commits++
						return nil, nil
					}}
					if outcome == "overwrite" || outcome == "exit-overwrite" {
						prepared.Existing = prepared.Paths
					}
					return prepared, nil
				}, nil
			}
			seams.startBackground()
			if err := a.HeadlessKey("enter"); err != nil {
				t.Fatal(err)
			}
			v, _ := a.flow.openPage()
			done := v.edit.pending
			if done == nil || !a.flow.controlDisabled(v, saveWriteControl) {
				t.Fatal("save did not wait for the worker")
			}
			if err := a.HeadlessKey("enter"); err != nil || starts != 1 || commits != 0 {
				t.Fatal("a second submit reached the pending write", err, starts, commits)
			}
			if outcome == "cancel" {
				if err := a.HeadlessKey("escape"); err != nil || a.Screen() != ScreenTown {
					t.Fatal("cancel did not leave the page", err, a.Screen())
				}
			}
			close(release)
			deadline := time.After(5 * time.Second)
			if outcome == "cancel" {
				select {
				case <-done:
					if commits != 0 {
						t.Fatal("cancelled save committed")
					}
				case <-deadline:
					t.Fatal("cancelled save worker did not finish")
				}
				return
			}
			if outcome == "exit" || outcome == "exit-overwrite" {
				a.flow.flushPendingSave()
				if outcome == "exit" && commits != 1 || outcome == "exit-overwrite" && commits != 0 {
					t.Fatalf("exit committed %d writes", commits)
				}
				return
			}
			for v.edit.pending != nil {
				select {
				case <-deadline:
					t.Fatal("save worker did not finish")
				default:
					if err := a.HeadlessStep(); err != nil {
						t.Fatal(err)
					}
				}
			}
			if outcome == "failure" {
				if a.Screen() != ScreenSave || v.edit.pending != nil || a.HeadlessMessageText() == "" || commits != 0 {
					t.Fatal("failed preparation did not return to the editor")
				}
				return
			}
			if outcome == "overwrite" {
				if !v.confirming() || commits != 0 {
					t.Fatal("existing slot bypassed confirmation")
				}
				mustSaveAction(t, a, "overwrite")
			}
			if commits != 1 || a.Screen() != ScreenTown {
				t.Fatal("write did not finish once", commits, a.Screen())
			}
		})
	}
}

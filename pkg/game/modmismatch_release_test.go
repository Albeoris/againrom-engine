package game

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/ui"
)

// mismatchMods writes the fixture mods under a new folder: alpha in version,
// with a skill_cap setting its script applies; beta, a second mod that sets a
// rule; and extra mods m01..mNN that set a rule too. Every one changes game
// state, so each is written into a save's mod mark.
func mismatchMods(t *testing.T, version string, extra int) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"alpha/mod.toml":      "id = \"alpha\"\ntitle = \"Alpha\"\nversion = \"" + version + "\"\nentry = \"main.star\"\n",
		"alpha/settings.toml": "[skill_cap]\nlabel = { en = \"Skill cap\" }\ntype = \"int\"\ndefault = 150\nmin = 100\nmax = 150\n",
		"alpha/main.star":     "def init(game, settings):\n    game.rules.skill_cap = settings.skill_cap\n",
		"beta/mod.toml":       "id = \"beta\"\ntitle = \"Beta\"\nversion = \"1.0\"\nentry = \"main.star\"\n",
		"beta/main.star":      "def init(game, settings):\n    game.rules.skill_cap = 140\n",
	}
	for i := 1; i <= extra; i++ {
		id := fmt.Sprintf("m%02d", i)
		files[id+"/mod.toml"] = "id = \"" + id + "\"\ntitle = \"" + id + "\"\nversion = \"2.0\"\nentry = \"main.star\"\n"
		files[id+"/main.star"] = "def init(game, settings):\n    game.rules.skill_cap = 130\n"
	}
	for name, body := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// withMismatchMods runs the mods ids of root on f, with the given -mod-setting
// arguments.
func withMismatchMods(t *testing.T, f *FrontEnd, root string, ids []string, settings ...string) *FrontEnd {
	t.Helper()
	if len(ids) == 0 {
		return f
	}
	entries, err := mod.Resolve(root, ids)
	if err != nil {
		t.Fatal(err)
	}
	var flags []mod.SettingFlag
	for _, s := range settings {
		flag, err := mod.ParseSettingFlag(s)
		if err != nil {
			t.Fatal(err)
		}
		flags = append(flags, flag)
	}
	res, err := modrt.Load(entries, BaseID(InspectInstall(os.Getenv("AGAINROM_ASSETS"))), flags, modrt.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range res.Set.Mods {
		if m.StateFree {
			t.Fatalf("fixture mod %s is state-free, so no mark names it", m.ID)
		}
	}
	if err := f.SetMods(res.Rules, res.Set, false); err != nil {
		t.Fatal(err)
	}
	return f
}

// The first save after loading takes the active rules and mod selection.
func loadWithCurrentMods(t *testing.T, f *FrontEnd, app *ui.App, row string, cap int32) {
	t.Helper()
	if err := app.HeadlessActivate(row); err != nil || app.Screen() != ui.ScreenMap {
		t.Fatalf("LOAD %q failed on %v with %q, %v", row, app.Screen(), app.HeadlessMessage(), err)
	}
	if w, open := app.HeadlessModMismatch(); open {
		t.Fatalf("unexpected mod mismatch %v", w.Rows)
	}
	if got := f.live.world.Rules().SkillCap(); got != cap {
		t.Fatalf("skill cap after LOAD is %d, want %d", got, cap)
	}
	raw := exportSave(t, f)
	mark, present, err := savedModMark(raw)
	active := f.ModSet().Marked()
	if err != nil || present != !active.Empty() || present && mark.SetDigest != active.Digest() {
		t.Fatalf("new SAVE has mark %v (%v), want %v, %v", mark.SetRecord, present, active.Record(), err)
	}
}

func TestReleaseLoadPageListsEveryModMismatch(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	v10, v11 := mismatchMods(t, "1.0", 12), mismatchMods(t, "1.1", 0)
	save := func(f *FrontEnd, who string) SaveStore {
		t.Helper()
		f.SetDeterministicFrames(true)
		store := SaveStore{Dir: t.TempDir()}
		party := f.ChargenParty(ui.ChargenResult{Name: who, Choices: []int{1, 0, 0}, Stats: []int{31, 27, 24, 29}})
		if err := f.App(who).OpenMission(f.MissionOpenerWith(10, party)); err != nil {
			t.Fatalf("open mission 10: %v", err)
		}
		saveTo, _, _ := f.SaveSeams(store, OriginalStore{}, nil)
		if name, err := saveTo(true); err != nil || !IsOriginal(name) {
			t.Fatalf("mission SAVE wrote %q: %v", name, err)
		}
		return store
	}
	marked := save(withMismatchMods(t, releaseFront(t), v10, []string{"alpha"}), "Marked")
	plain := save(releaseFront(t), "Plain")
	loadPage := func(f *FrontEnd, store SaveStore) *ui.App {
		t.Helper()
		f.SetDeterministicFrames(true)
		app := f.App("mod mismatch")
		app.Layout(640, 480)
		f.ConfigureSaveSeams(app, store, OriginalStore{}, nil)
		if err := app.HeadlessKey("load"); err != nil || app.Screen() != ui.ScreenLoad {
			t.Fatal("Load page", err, app.Screen())
		}
		return app
	}
	extras := []string{"alpha"}
	for i := 1; i <= 12; i++ {
		extras = append(extras, fmt.Sprintf("m%02d", i))
	}
	for _, c := range []struct {
		name     string
		save     SaveStore
		root     string
		ids      []string
		settings []string
		cap      int32
	}{
		{"version", marked, v11, []string{"alpha"}, nil, 150},
		{"missing", marked, "", nil, nil, 100},
		{"extra-state-mod", marked, v10, []string{"alpha", "beta"}, nil, 140},
		{"setting", marked, v10, []string{"alpha"}, []string{"alpha.skill_cap=120"}, 120},
		{"unmarked", plain, v10, []string{"alpha"}, nil, 150},
		{"many", marked, v10, extras, nil, 130},
		{"same", marked, v10, []string{"alpha"}, nil, 150},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := withMismatchMods(t, releaseFront(t), c.root, c.ids, c.settings...)
			app := loadPage(f, c.save)
			t.Cleanup(app.StopAudio)
			if len(app.HeadlessRows()) != 1 {
				t.Fatalf("Load rows %v, want the one save", app.HeadlessRows())
			}
			loadWithCurrentMods(t, f, app, "@first", c.cap)
		})
	}
}

func TestReleaseSecondGameLoadPageListsModMismatches(t *testing.T) {
	v10, v11 := mismatchMods(t, "1.0", 0), mismatchMods(t, "1.1", 0)
	dir := t.TempDir()
	app := secondPageApp(t, withMismatchMods(t, secondGameFront(t), v10, []string{"alpha"}), dir)
	enterSecondCampaignMission(t, app)
	secondSaveVia(t, app, "", "Mods")
	f := withMismatchMods(t, secondGameFront(t), v11, []string{"alpha"})
	cold := secondPageApp(t, f, dir)
	if err := cold.HeadlessActivate("load game"); err != nil {
		t.Fatal(err)
	}
	loadWithCurrentMods(t, f, cold, "Mods", 150)
	if f.ModSet().Mods[0].Version != "1.1" {
		t.Fatalf("loaded old version %v", f.ModSet())
	}
}

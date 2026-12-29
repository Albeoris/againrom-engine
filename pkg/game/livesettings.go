package game

import (
	"cmp"
	"fmt"
	"slices"

	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// partySetting is a value of the campaign entry. The record names a choice by
// its key, so the value outlives an edit of the mod.
type partySetting struct {
	Member string `json:"member,omitempty"`
	mod.SettingRecord
}

// Mission rows and queued orders use field numbers. A new mod can shift every
// number, so keep the names needed to interpret them when the set changes.
type savedLiveField struct {
	Mod, Key      string
	Hero, Boolean bool
	Choices       []string `json:",omitempty"`
}

func settingOrder(p currentPendingCommand) bool {
	return p.Command.Kind == sim.KindHeroSetting || p.Command.Kind == sim.KindModSetting
}

func (a *currentActionData) nameLiveFields(r sim.Rules) {
	if len(a.LiveSettings) == 0 && (a.Pending == nil || !slices.ContainsFunc(a.Pending.Commands, settingOrder)) {
		return
	}
	for _, f := range r.LiveFields() {
		a.LiveKeys = append(a.LiveKeys, savedLiveField{f.Mod, f.Key, f.Hero, f.Boolean, f.Choices})
	}
}

func (a *currentActionData) rebindLiveFields(r sim.Rules) {
	fields := r.LiveFields()
	type fieldKey struct{ mod, key string }
	index := make(map[fieldKey]int32, len(fields))
	for i, f := range fields {
		index[fieldKey{f.Mod, f.Key}] = int32(i)
	}
	rebind := func(field, value int32) (int32, int32, bool) {
		// Older saves give no names. Never assign their numbers to another mod.
		if field < 0 || int(field) >= len(a.LiveKeys) {
			return 0, 0, false
		}
		old := a.LiveKeys[field]
		i, ok := index[fieldKey{old.Mod, old.Key}]
		if !ok {
			return 0, 0, false
		}
		f := fields[i]
		if old.Hero != f.Hero || old.Boolean != f.Boolean || (len(old.Choices) > 0) != (len(f.Choices) > 0) {
			return 0, 0, false
		}
		if len(old.Choices) != 0 {
			if value < 0 || int(value) >= len(old.Choices) {
				return 0, 0, false
			}
			value = int32(slices.Index(f.Choices, old.Choices[value]))
		}
		return i, value, value >= f.Min && value <= f.Max
	}
	kept := a.LiveSettings[:0]
	for _, row := range a.LiveSettings {
		i, n, ok := rebind(row.Field, row.Value)
		if ok && fields[i].Default != n {
			row.Field, row.Value = i, n
			kept = append(kept, row)
		}
	}
	a.LiveSettings = kept
	weapon := r.Decision(rules.Weapon).Decide != nil
	if !weapon {
		a.HandSets = nil
	}
	if q := a.Pending; q != nil {
		orders := q.Commands[:0]
		for _, order := range q.Commands {
			c := &order.Command
			if c.Kind == sim.KindHandSet && !weapon {
				continue
			}
			if settingOrder(order) {
				i, n, ok := rebind(c.X, c.Y)
				if !ok {
					continue
				}
				c.X, c.Y = i, n
			}
			orders = append(orders, order)
		}
		q.Commands = orders
	}
	a.LiveKeys = nil
	a.nameLiveFields(r)
}

func liveRecord(f rules.LiveField, n int32) mod.SettingRecord {
	v := mod.Value{Kind: mod.KindInt, Int: int64(n)}
	if f.Boolean {
		v = mod.Value{Kind: mod.KindBool, Bool: n != 0}
	} else if len(f.Choices) > 0 {
		v = mod.Value{Kind: mod.KindChoice, Str: f.Choices[n]}
	}
	return mod.SettingValue{Key: f.Key, Value: v}.Record()
}

func compareEntry(a, b partySetting) int {
	if a.Member != b.Member {
		return cmp.Compare(a.Member, b.Member)
	}
	return cmp.Compare(a.Key, b.Key)
}

var liveKind = modKind[partySetting, partySetting]{
	noun: "live settings", limit: 1 << 20,
	keep:   func(rows []partySetting) []partySetting { return slices.Clone(rows) },
	toMark: func(s partySetting) partySetting { return s },
	fromList: func(id string, rows []partySetting) ([]partySetting, error) {
		for i, s := range rows {
			if s.Key == "" || i > 0 && compareEntry(rows[i-1], s) >= 0 {
				return nil, fmt.Errorf("unordered live settings of %s", id)
			}
		}
		return rows, nil
	},
	town:     func(t *Town) *modStore[partySetting] { return &t.liveEntry },
	snapshot: func(s *Snapshot) modStore[partySetting] { return s.liveEntry },
}

// entryField is the field v is a value of and its number there; false where
// the field, its type or the choice is gone or the value is the default.
func entryField(r sim.Rules, id string, v partySetting) (int32, int32, bool) {
	for i, f := range r.LiveFields() {
		if f.Mod != id || f.Key != v.Key || f.Hero != (v.Member != "") {
			continue
		}
		val, err := v.Parse()
		if err != nil || v.Kind != liveRecord(f, f.Default).Kind {
			break
		}
		n := val.Int
		switch val.Kind {
		case mod.KindBool:
			if val.Bool {
				n = 1
			}
		case mod.KindChoice:
			n = int64(slices.Index(f.Choices, val.Str))
		}
		return int32(i), int32(n), n >= int64(f.Min) && n <= int64(f.Max) && n != int64(f.Default)
	}
	return 0, 0, false
}

func checkEntry(store modStore[partySetting], r sim.Rules, changed bool) error {
	for id, rows := range store {
		kept := rows[:0]
		for _, v := range rows {
			if _, _, ok := entryField(r, id, v); ok {
				kept = append(kept, v)
				continue
			}
			if !changed {
				return fmt.Errorf("invalid campaign setting %s.%s", id, v.Key)
			}
		}
		if len(kept) == 0 {
			delete(store, id)
		} else {
			store[id] = kept
		}
	}
	return nil
}

func seatLiveEntry(c carrierSeat) error {
	if !c.r.fresh() || c.r.town == nil || len(c.r.town.liveEntry) == 0 || c.r.fill.local == localHuman {
		return nil
	}
	w := c.ms.World
	var values []sim.LiveSetting
	for id, rows := range c.r.town.liveEntry {
		for _, v := range rows {
			field, n, ok := entryField(w.Rules(), id, v)
			if !ok {
				continue
			}
			var actor sim.EntityID
			if v.Member != "" {
				found := false
				for j, m := range c.ms.Party {
					if j < len(c.ms.Start.IDs) && m.ID == v.Member {
						actor, found = c.ms.Start.IDs[j], true
						break
					}
				}
				if !found {
					continue
				}
			}
			values = append(values, sim.LiveSetting{Actor: actor, Field: field, Value: n})
		}
	}
	return w.SeatLiveSettings(values)
}

func carryLiveEntry(c carrierTown) error {
	if c.w == nil || c.t == nil {
		return nil
	}
	fields := c.w.Rules().LiveFields()
	if len(fields) == 0 {
		return nil
	}
	members := map[sim.EntityID]string{}
	for id, p := range c.roster {
		if p.MainHero() {
			members[id] = p.ID
		}
	}
	for i, p := range c.party {
		if i < len(c.ids) {
			members[c.ids[i]] = p.ID
		}
	}
	present := map[string]bool{"": true}
	for _, id := range members {
		present[id] = true
	}
	store := modStore[partySetting]{}
	for id, rows := range c.t.liveEntry {
		for _, v := range rows {
			if !present[v.Member] {
				store[id] = append(store[id], v)
			}
		}
	}
	for _, row := range c.w.LiveSettings() {
		f := fields[row.Field]
		v := partySetting{SettingRecord: liveRecord(f, row.Value)}
		if f.Hero {
			v.Member = members[row.Actor]
			if v.Member == "" {
				continue
			}
		}
		store[f.Mod] = append(store[f.Mod], v)
	}
	for _, rows := range store {
		slices.SortFunc(rows, compareEntry)
	}
	c.t.liveEntry = store
	return nil
}

func liveOption(s rules.LiveField, v int32) ui.LiveOption {
	return ui.LiveOption{Mod: s.Mod, Key: s.Key, Label: s.Label, Choices: s.ChoiceLabels,
		Boolean: s.Boolean, Min: int(s.Min), Max: int(s.Max), Default: int(s.Default), Value: int(v)}
}

func (f *FrontEnd) liveOptions(hero bool, actor uint32) []ui.LiveOption {
	mw := f.live
	return mw.liveOptions(hero, actor, func() bool { return f.live == mw })
}

func (mw *mapWorld) liveOptions(hero bool, actor uint32, active func() bool) []ui.LiveOption {
	if mw == nil || mw.world == nil || len(mw.world.Rules().LiveFields()) == 0 {
		return nil
	}
	w := mw.world
	id := sim.EntityID(actor)
	if hero && !w.LiveHero(id) {
		return nil
	}
	var out []ui.LiveOption
	for i, s := range w.Rules().LiveFields() {
		if s.Hero != hero {
			continue
		}
		field := int32(i)
		order := func(v int32) sim.Command {
			if hero {
				return sim.SetHeroSetting(mw.localSlot, id, field, v)
			}
			return sim.SetModSetting(mw.localSlot, field, v)
		}
		v := w.LiveValue(id, field)
		cmd := order(v)
		row := liveOption(s, v)
		if w.MaySetLive(cmd) {
			row.Set = func(n int) {
				c := order(int32(n))
				if active() && w.MaySetLive(c) {
					mw.pending = append(mw.pending, c)
				}
			}
		}
		preview := func(commands []sim.Command) {
			for _, c := range commands {
				if c.Kind == cmd.Kind && c.Entity == cmd.Entity && c.Player == cmd.Player && c.X == field && w.MaySetLive(c) {
					row.Value, row.Pending = int(c.Y), true
				}
			}
		}
		mw.eachQueued(preview)
		out = append(out, row)
	}
	return out
}

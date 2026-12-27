def on_cast(e):
    repeat = None
    for s in e.spells:
        if not s.attack or e.hero.mana - s.cost < e.settings.reserve:
            continue
        arrow = s.id == 1 and e.settings.arrow
        lightning = (s.id == 10 or s.id == 13) and e.settings.lightning
        if not (arrow or lightning):
            continue
        for t in s.targets:
            if t.hp > 0:
                if s.id != e.settings.last:
                    return change("last", s.id, (s.id, t.id))
                repeat = (s.id, t.id)
                break
    return repeat

title = tr("Spell rotation", "Чередование заклинаний")

def rotation(v):
    return ui.window(title,
        ui.tip(ui.check("arrow"), tr("Use Fire Arrow on the nearest standing target.", "Бить огненной стрелой ближайшего врага на ногах.")),
        ui.tip(ui.check("lightning"), tr("Alternate with Fire Arrow when both are available.", "Чередовать с огненной стрелой, когда доступны обе.")),
        ui.tip(ui.slider("reserve"), tr("Mana left after either attack.", "Сколько маны оставить после любой из двух атак.")))

ui.entry("book", title, rotation, hero="mage", key=True)

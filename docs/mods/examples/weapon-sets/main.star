def choose(e, reserve):
    a = e.first
    b = e.second
    if e.current.allowed and (not a.ready or not b.ready):
        return None
    if not a.ready or not a.allowed:
        return 2 if b.ready and b.allowed else None
    if not b.ready or not b.allowed:
        return 1
    if reserve:
        return 2
    if e.settings.mode == "range":
        if a.reach < b.reach and e.distance > a.reach:
            return 2
        if b.reach < a.reach and e.distance <= b.reach:
            return 2
    return 1

def on_weapon(e):
    s = e.settings
    automatic = s.mode != "manual"
    threshold = min(100, s.low + 10) if s.hurt else s.low
    hurt = automatic and s.low > 0 and e.hero.hp * 100 < e.hero.max_hp * threshold
    answer = None
    if automatic:
        answer = choose(e, hurt or (s.magic and e.casting))
        if (answer == 1 and e.first.worn) or (answer == 2 and e.second.worn):
            answer = None
    if hurt != (s.hurt != 0):
        return change("hurt", hurt, answer)
    return answer

title = tr("Weapon sets", "Комплекты оружия")

def gear(v):
    return ui.window(title,
        ui.kit(1), ui.kit(2),
        ui.button("swap", tr("Switch weapons", "Сменить оружие")),
        ui.select("mode", [tr("Manual", "Вручную"), tr("By range", "По дистанции"), tr("Prefer I", "Предпочитать I")]),
        ui.tip(ui.check("magic"), tr("In automatic modes, use II while a visible enemy casts a spell.", "В авторежиме выбрать II, пока видимый враг колдует.")),
        ui.tip(ui.slider("low"), tr("In automatic modes, keep II until health recovers 10 points above the threshold. Zero disables this rule.", "В авторежиме оставить II, пока здоровье не превысит порог на 10 п. п. Ноль отключает правило.")))

def on_press(p):
    if p.id == "swap":
        return ui.swap()

ui.entry("hero", title, gear, hero="fighter", key=True)

def on_attack_finished(e):
    if e.hit_worth <= 0:
        return
    if not e.party:
        give_experience(e.target, e.hit_worth // 20)
    elif not e.hit:
        give_experience(e.attacker, e.hit_worth // 2)

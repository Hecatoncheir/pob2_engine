package engine

// Буря занимает руку до возврата оружия. Её прочность общая для сотрясений
// и пролётов. Заранее списывать прочность за будущие события нельзя.
type tempestPlacement struct {
	owner               *damageGroup
	shot, slam          objectClock
	end, left, cooldown float64
}

func (f *fight) placeTempest(g *damageGroup) {
	s := g.damage.Stats
	if s["ObjectDuration"] <= 0 || s["MutewindDurability"] <= 0 {
		return
	}
	v := &tempestPlacement{
		owner: g, cooldown: g.ready, left: s["MutewindDurability"],
		end:  f.now + s["ObjectDuration"],
		shot: newObjectClock(s["ObjectMissiles"]), slam: newObjectClock(s["ObjectSlams"]),
	}
	v.shot.next += f.now
	v.slam.next += f.now
	f.tempest = v
	f.finishPlacement(g, s["ObjectDuration"])
}

func (v *tempestPlacement) boundary(next float64) float64 {
	if v == nil {
		return next
	}
	return min(next, v.end, v.shot.next, v.slam.next)
}

func (v *tempestPlacement) onCast(f *fight, g *damageGroup) {
	if v != nil && v.owner.payload.projectiles == g {
		v.contact(f, false)
	}
}

func (v *tempestPlacement) tick(f *fight) {
	if v == nil {
		return
	}
	if f.now+timeEpsilon >= v.end {
		f.tempest = nil
		return
	}
	// Отзыв имеет приоритет перед контактом, сотрясение перед снарядом.
	if f.now+timeEpsilon >= v.slam.next {
		v.slam.advance()
		v.contact(f, true)
	}
	if f.now+timeEpsilon >= v.shot.next {
		v.shot.advance()
		v.contact(f, false)
	}
}

func (v *tempestPlacement) contact(f *fight, slam bool) {
	s := v.owner.damage.Stats
	cost := 1.0
	if slam {
		cost = s["MutewindSlamHitCost"]
	}
	if cost <= 0 || v.left < cost || f.now+timeEpsilon >= v.end {
		return
	}
	v.left -= cost
	f.gems.add("MutewindDurabilityUsed", cost)
	if slam {
		f.gems.add("MutewindSlams", 1)
		v.owner.launchPayload(f, "MutewindTempestSnowballPlayer", f.now+s["MutewindSlamDelaySeconds"])
	} else {
		f.gems.add("MutewindProjectiles", 1)
		v.owner.tempestMissile(f, f.now+s["ObjectFlight"])
	}
	if v.left == 0 {
		v.release(f)
	}
}

// Снимаем только ожидание возврата. Перезарядка и уже начатые
// полёты продолжаются даже после исчерпания прочности.
func (v *tempestPlacement) release(f *fight) {
	f.tempest = nil
	v.owner.ready = max(v.cooldown, f.now)
	f.thrownUntil = f.now
	f.gems.add("ThrownWeaponSeconds", f.now-min(f.seconds, v.end))
	if v.owner.damage.Stats["ObjectRecall"] > 0 && v.end <= f.seconds+timeEpsilon {
		f.gems.add("ThrownRecalls", -1)
	}
}

package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	emergencyReload = "EmergencyReloadPlayer"
	shardScavenger  = "ShardScavengerPlayer"
	pinnacleAction  = "PinnacleOfPowerPlayer"
)

type instantState struct {
	emergencyReady, freeUntil, scavengeReady   float64
	grenades                                   []*damageGroup
	pinnacleReady, pinnacleEnd, pinnacleDamage float64
}

func instantBuff(r *calculation.Result, g build.Gem, a clientmeta.Action, mods modifier.List, val func(string) float64, duration float64, source string) {
	s := r.Stats
	speed := mods.Resolve("CooldownRecovery", nil).Apply(1, modifier.Exact) + a.QualityBonus(g.Quality, "base_cooldown_speed_+%")/100
	cooldown := float64(a.Cooldown[g.Level][1]) / 1000 / max(.01, speed)
	cost := mods.Resolve("SkillCost", nil).Apply(a.Timing(g.Level).Cost["Mana"], modifier.Floor)
	seconds := func(key string) float64 {
		return mods.Resolve("SkillDuration", nil).Apply(val(key)/1000, modifier.Exact)
	}
	switch a.ID {
	case emergencyReload:
		s["EmergencyMana"] = cost
		s["EmergencyCooldown"] = cooldown
		s["EmergencyDuration"] = seconds("base_osm_duration")
		s["EmergencyMore"] = val("emergency_reload_damage_+%_final")
		assumption(r, source, "Экстренная перезарядка используется при первом пустом магазине. Усиливаются только болты, заряженные этим применением и выпущенные до конца эффекта.")
	case shardScavenger:
		s["ShardFreeSeconds"] = duration
		s["ShardInterval"] = val("base_secondary_skill_effect_duration") / 1000
		assumption(r, source, "Собиратель осколков реагирует на расход состояния или полностью разрушенной брони. Пополнение гранат ограничено вместимостью каждого умения.")
	case pinnacleAction:
		s["PinnacleMana"] = cost
		s["PinnacleCooldown"] = cooldown
		s["PinnacleDuration"] = seconds("elemental_power_buff_base_duration_ms")
		s["PinnaclePerCharge"] = val("elemental_power_elemental_damage_+%_final_per_power_charge")
		assumption(r, source, "Вершина мощи применяется при полных зарядах энергии и наличии маны. Тип исходного урона сохраняется, весь удар участвует в расчёте стихийных состояний.")
	}
}

func (p *rotationPlan) setupInstant(r *calculation.Result) {
	f := p.fight
	s := r.Stats
	if s["EmergencyDuration"] > 0 && len(f.ammo.stocks) == 0 {
		missing(r, "gem.emergency", "Для экстренной перезарядки нужен арбалет и активная группа с магазином болтов.")
	}
	if s["ShardFreeSeconds"] > 0 {
		p.prepareScavenger(r)
	}
	if s["PinnaclePerCharge"] > 0 && len(p.groups) > 0 {
		f.gems.track = true
		f.activatePinnacle()
	}
}

func (f *fight) payInstant(cost float64) bool {
	if f.mana.current+timeEpsilon < cost {
		return false
	}
	before := f.mana.current
	f.mana.spend(cost)
	f.air.crossing(before, f.mana.current, f.now)
	f.gems.spend(f.now, cost)
	return true
}
func (f *fight) activatePinnacle() {
	v, s := &f.gems.instant, f.gems.stats
	if s["PinnaclePerCharge"] <= 0 || f.now < max(v.pinnacleEnd, v.pinnacleReady) || f.now >= f.seconds {
		return
	}
	p := &f.charges.pools[power]
	if p.limit <= 0 || p.current < p.limit || !f.payInstant(s["PinnacleMana"]) {
		return
	}
	n := p.current
	p.spend(n, 0)
	p.lastSpent = f.now
	f.charges.surge.gain(f.now, n)
	v.pinnacleEnd = f.now + s["PinnacleDuration"]
	v.pinnacleReady = f.now + s["PinnacleCooldown"]
	v.pinnacleDamage = n * s["PinnaclePerCharge"]
	f.gems.add("PinnacleCharges", n)
	f.gems.add("PinnacleSeconds", min(f.seconds, v.pinnacleEnd)-f.now)
}
func (f *fight) pinnacleMultiplier() float64 {
	v := &f.gems.instant
	if f.now < v.pinnacleEnd {
		return 1 + v.pinnacleDamage/100
	}
	return 1
}

func (f *fight) emergencyLoad(g *damageGroup) bool {
	v, s := &f.gems.instant, f.gems.stats
	if s["EmergencyDuration"] <= 0 || f.now < v.emergencyReady || g.stock.free > 0 || !f.payInstant(s["EmergencyMana"]) {
		return false
	}
	for _, clip := range f.ammo.stocks {
		count := int(clip.damage.Stats["BoltCount"])
		clip.stock.free = count
		clip.stock.empowered = count
		clip.stock.until = f.now + s["EmergencyDuration"]
	}
	f.magazine = magazine{group: g.index, left: g.stock.free}
	g.stock.free = 0
	v.emergencyReady = f.now + s["EmergencyCooldown"]
	f.gems.add("EmergencyLoads", 1)
	return true
}

func (f *fight) freeBolt(g *damageGroup) bool {
	u := &g.stock
	u.bonus = 0
	free := f.now < f.gems.instant.freeUntil
	if u.empowered > 0 && f.now < u.until {
		u.bonus = f.gems.stats["EmergencyMore"]
		f.gems.add("EmergencyBolts", 1)
	}
	if free {
		f.gems.add("FreeShardShots", 1)
		return true
	}
	if u.empowered > 0 && g.ammoCredit+g.damage.Stats["AmmoSaveChance"] < 100 {
		u.empowered--
	}
	return false
}

func (f *fight) scavengeShards() {
	v, s := &f.gems.instant, f.gems.stats
	if s["ShardFreeSeconds"] <= 0 || f.now+timeEpsilon < v.scavengeReady {
		return
	}
	v.scavengeReady = f.now + s["ShardInterval"]
	v.freeUntil = f.now + s["ShardFreeSeconds"]
	f.gems.add("ShardActivations", 1)
	for _, clip := range f.ammo.stocks {
		if clip.index == f.magazine.group {
			f.magazine.left = int(clip.damage.Stats["BoltCount"])
			clip.stock.empowered = 0
			f.gems.add("ShardReloads", 1)
		}
	}
	for _, g := range v.grenades {
		u := g.grenade
		data := g.damage.Stats
		u.refill(f.now, data)
		if u.stock < int(data["StoredUses"]) {
			u.stock++
			f.gems.add("ShardGrenades", 1)
		}
	}

}

func (p *rotationPlan) prepareScavenger(r *calculation.Result) {
	f := p.fight
	for _, g := range p.groups {
		if g.grenade != nil {
			f.gems.instant.grenades = append(f.gems.instant.grenades, g)
		}
	}
	if len(f.ammo.stocks)+len(f.gems.instant.grenades) == 0 {
		missing(r, "gem.shards", "Для пополнения добавьте боеприпасы арбалета или гранаты.")
	}
}

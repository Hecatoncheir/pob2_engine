package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
)

type crystalSupportState struct {
	life, groundSeconds, dps, powerCost, growth, growthCap, maxGrowth float64
	replace, attack, miss                                             bool
	ground                                                            dotWindow
	shards                                                            *childAttack
	perWall                                                           int
	fragmentDelay                                                     float64
	stock                                                             useStock
	cooldown                                                          map[string]float64
}

func crystalSupport(c clientmeta.Chain) bool {
	for _, a := range c.Linked {
		if len(a.Parts) != 1 {
			return false
		}
	}
	switch c.Root.ID {
	case "SupportHoarfrostPlayer":
		return len(c.Linked) == 1 && c.Linked[0].ID == "TriggeredHoarfrostPlayer"
	case "SupportCreepingChillPlayer":
		return len(c.Linked) == 1 && c.Linked[0].ID == "TriggeredCreepingChillPlayer"
	case "SupportSplinteringIcePlayer":
		return len(c.Linked) == 2 && c.Linked[0].Has("Projectile") && c.Linked[1].Has("Projectile")
	}
	return false
}

func (g *damageGroup) prepareCrystalSupports(m build.Model, r *calculation.Result, part clientmeta.Part, duration float64) {
	v := g.crystals
	level := int(g.damage.Stats["EffectiveGemLevel"])
	if level < 1 && g.index > 0 && g.index <= len(m.Groups) {
		level = m.Groups[g.index-1].Gems[0].Level
	}
	base := configured(m, "baseCrystalLife", part.Value(level, "frost_wall_maximum_life"))
	v.life = g.damage.Mods.Resolve("CrystalLife", nil).Apply(base, modifier.Floor)
	v.attack = g.id != frostWallID
	v.replace = g.bonus("ReplaceCrystals") > 0
	if v.replace {
		v.groundSeconds = duration
		v.dps = g.bonus("HoarfrostPerMinute") * v.life / 1000 / 60
		assumption(r, g.id, "Изморозь заменяет кристалл. Время действия взято у исходного кристалла. Урон рассчитан по коэффициенту за минуту на 1 000 здоровья. Одновременные области не складываются.")
	} else if g.index > 0 && g.index <= len(m.Groups) {
		v.miss = m.Config["crystalFragmentMiss"].Value == "true"
		g.crystalChildren(m.Groups[g.index-1].Gems, r, level)
	}
	scope := modifier.Scope{"cold": true, "dot": true, "area": true}
	v.dps = g.damage.Mods.Resolve("Damage", scope).Apply(v.dps, modifier.Exact)
}

func (g *damageGroup) crystalChildren(gems []build.Gem, r *calculation.Result, level int) {
	for _, gem := range gems {
		if !gem.Enabled {
			continue
		}
		chains := clientmeta.Actions(gem.ID)
		if len(chains) != 1 || !crystalSupport(chains[0]) {
			continue
		}
		c := chains[0]
		switch c.Root.ID {
		case "SupportCreepingChillPlayer":
			g.setupCreeping(r, c.Linked[0].Parts[0], level)
		case "SupportSplinteringIcePlayer":
			g.setupIceFragments(r, c, level)
		}
	}
}

func (g *damageGroup) setupCreeping(r *calculation.Result, p clientmeta.Part, level int) {
	v := g.crystals
	v.powerCost = g.bonus("CrystalPowerCost")
	if v.powerCost <= 0 {
		return
	}
	v.growth = p.Value(level, "active_skill_ground_effect_radius_+%_final_per_second")
	v.growthCap = p.Value(level, "active_skill_ground_effect_radius_+%_final_per_second_max")
	v.groundSeconds = g.damage.Mods.Resolve("SkillDuration", nil).Apply(p.Value(level, "base_skill_effect_duration")/1000, modifier.Exact)
	pct := p.Value(level, "support_creeping_chill_cold_damage_equal_to_%_ice_crystal_maximum_life")
	v.dps = (p.Value(level, "base_cold_damage_to_deal_per_minute") + v.life*pct/100) / 60
	assumption(r, g.id, "Ползучий хлад расходует один заряд при создании стены. Цель остаётся в области. Доля здоровья кристалла прибавляется к базовому урону за минуту. Порядок масштабирования требует сверки с игрой.")
}

func (v *crystalPlan) cover(f *fight, g *damageGroup) {
	if v.dps <= 0 {
		return
	}
	if !v.replace {
		if f.charges.pools[power].current < v.powerCost || f.charges.consume(g, power, v.powerCost) == 0 {
			return
		}
		f.gems.add("CreepingChillActivations", 1)
	}
	g.damage.DotType = "Cold"
	g.damage.Stats["DotDPS"] = v.dps
	v.ground.apply(f.now, v.groundSeconds, f.seconds)
	active := min(f.seconds-f.now, v.groundSeconds)
	v.maxGrowth = max(v.maxGrowth, min(v.growthCap, v.growth*active))
	f.gains.chilled.start(f.now, f.seconds, v.groundSeconds*1000, 1)
}

func (v *crystalPlan) report(s map[string]float64, prefix string) {
	s["CrystalExplosions"] += v.explosions
	s[prefix+"CrystalExplosions"] += v.explosions
	s[prefix+"IceCrystalLife"] = v.life
	if v.dps > 0 {
		s[prefix+"CrystalGroundSeconds"] = v.ground.seconds
		s[prefix+"CrystalGroundDPS"] = v.dps
		s[prefix+"CrystalRadiusGrowthPct"] = v.maxGrowth
	}
}

func (g *damageGroup) setupIceFragments(r *calculation.Result, c clientmeta.Chain, level int) {
	v := g.crystals
	threshold := g.bonus("CrystalFragmentLife")
	if threshold <= 0 || v.shards != nil {
		return
	}
	a := c.Linked[0]
	if v.attack {
		a = c.Linked[1]
	}
	cd := a.Cooldown[level]
	if cd[0] <= 0 || cd[1] <= 0 {
		warn(r, g.id, "Нет запаса срабатываний кусков льда для выбранного уровня.")
		return
	}
	v.stock.stock = cd[0]
	v.cooldown = map[string]float64{"Cooldown": float64(cd[1]) / 1000, "StoredUses": float64(cd[0])}
	v.perWall = int(math.Floor(v.life / threshold))
	v.fragmentDelay = a.Parts[0].Value(level, "base_skill_detonation_time") / 1000
	if v.attack {
		d := childDamage(g.damage, a, level, false)
		v.shards = &childAttack{hit: &damageGroup{index: g.index, id: a.ID, damage: d, automatic: true, grantedAttack: true}}
	} else {
		src := gemTrigger{part: a.Parts[0], level: level}
		v.shards = triggeredPart(g, a, level, "Cold", src.average("Cold"))
	}
	g.children = append(g.children, v.shards)
	assumption(r, g.id, "Кристалл теряет весь запас здоровья при разрушении. Пороги потери проверяются для каждого участка. Куски льда попадают после задержки взрыва, если в условиях не указан промах.")
}

package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Запал и восстановление применений принадлежат разным шкалам времени.
// Источник обоих значений — действие камня из таблиц GGG.
func setupRanged(m build.Model, r *calculation.Result, main equipment, g build.Gem, source string, index int) bool {
	a, ok := clientmeta.Grenade(g.ID)
	if !ok {
		if !setupBolt(m, r, main, g, source, index) {
			return false
		}
		setupIgnitedTarget(m, r, g, source)
		return true
	}
	stock := a.Cooldown[g.Level][0]
	delay := a.Parts[0].Stats["base_skill_detonation_time"]
	if stock < 1 || delay <= 0 || r.Stats["BaseCooldown"] <= 0 {
		warn(r, source, "Неизвестны параметры запала или восстановления применений гранаты.")
		return false
	}
	if index > 0 {
		r.Stats["ChildFuseSeconds"] = a.Parts[index].Stats["base_skill_detonation_time"] / 1000
	}
	r.Stats["GrenadeFuseSeconds"] = delay/1000 + r.Stats["ChildFuseSeconds"]
	r.Stats["StoredUses"] = float64(stock)
	assumption(r, source+".fuse", "Учтён взрыв одной гранаты выбранного типа у цели. В начале боя доступны все применения. Все брошенные гранаты считаются в области взрывного выстрела.")
	if !grenadeEffects(m, r, g, a, source) {
		warn(r, source+".secondary", "Рассчитано попадание выбранной части. Побочные эффекты гранаты и перекрытие областей не учтены.")
	}
	return true
}

func boltProperties(m build.Model, r *calculation.Result, a clientmeta.Ammunition, g build.Gem, p clientmeta.Part, source string) {
	s := r.Stats
	if n := p.Values[g.Level]["apply_X_armour_break_on_hit"]; n > 0 {
		s["BaseArmourBreak"] = n
	}
	if n := p.Stats["base_number_of_projectiles"]; n > 0 {
		s["BoltProjectiles"] = n + math.Floor(a.Shot.Quality["base_number_of_projectiles"]*float64(g.Quality)/1000)
	}
	if n := p.Stats["shock_effect_+%"]; n != 0 {
		r.Modifiers.Add("ShockMagnitude", modifier.Increase, n, source)
	}
	if n := p.Stats["active_skill_shock_chance_+%_final"]; n != 0 {
		r.Modifiers.Add("ShockChance", modifier.More, n, source)
	}
	if n := a.Shot.Quality["active_skill_shock_duration_+%_final"]; n != 0 {
		r.Modifiers.Add("ShockDuration", modifier.More, n*float64(g.Quality)/1000, source)
	}
	if a.Shot.Has("Detonator") {
		s["GrenadeDetonator"] = 1
	}
	switch a.Shot.ID {
	case "MeleeCrossbowPlayer":
		s["BoltRecoilPerShot"] = p.Stats["crossbow_barrage_recoil_per_shot"]
		s["BoltRecoilLimit"] = p.Stats["crossbow_barrage_total_recoil_buff_count"]
		s["BoltRecoilSeconds"] = p.Stats["crossbow_barrage_debuff_duration_ms"] / 1000
		assumption(r, source+".aim", "Выстрел направлен в одну цель. Отклонение прицела от отдачи не меняет заданную вероятность попадания.")
	case "GlacialBoltPlayer":
		s["SpecialBoltLevel"] = float64(g.Level)
	case "ExplosiveShotPlayer", "ArmourPiercingBoltsPlayer":
	default:
		if specialBolt(m, r, a, g, p, source) {
			return
		}
		warn(r, source+".variant", "Рассчитано попадание выбранной части. Условия её срабатывания, наложение нескольких снарядов и особые эффекты боеприпаса требуют отдельной проверки.")
	}
}

// Вторая вспышка — доля урона уже действующего поджога, а не новый удар оружием.
func setupIgnitedTarget(m build.Model, r *calculation.Result, g build.Gem, source string) {
	a, ok := clientmeta.Ammo(g.ID)
	if !ok || a.Shot.ID != "ExplosiveShotPlayer" || len(a.Shot.Parts) < 3 {
		return
	}
	dps := configured(m, "enemyIgniteDPS", 0)
	if dps <= 0 {
		if m.Config["enemyIgnited"].Value == "true" {
			missing(r, "enemyIgniteDPS", "Для дополнительного взрыва укажите урон активного поджога до сопротивления цели.")
		}
		return
	}
	if m.Config["enemyIgnited"].Value == "false" {
		missing(r, "enemyIgnited", "Урон поджога задан для неподожжённой цели. Дополнительный взрыв отключён.")
		return
	}
	pct := a.Shot.Parts[2].Stats["explosive_shot_secondary_explosion_ignite_damage_per_second_%_as_unscaled_fire_damage"]
	r.Stats["IgnitedExplosionBase"] = dps * pct / 100
	assumption(r, source+".ignited", "Цель остаётся под действием указанного поджога весь бой. Вторичный взрыв не получает повторно прибавки урона оружия.")
}

func (g *damageGroup) secondaryExplosion() float64 {
	v := g.damage.Stats["IgnitedExplosionBase"]
	return v * max(0, 1-g.damage.Target.Resist["Fire"]/100) * g.damage.ExpectedHits()
}

type pendingGrenade struct {
	group                                     *damageGroup
	mini                                      bool
	at, factor, childFuse, launched, heatFire float64
}

func (g *damageGroup) prepareGrenade() {
	s := g.damage.Stats
	if s["GrenadeFuseSeconds"] > 0 || s["OilDurationMS"] > 0 {
		g.grenade = &useStock{stock: int(s["StoredUses"])}
	}
}

func (f *fight) launch(g *damageGroup, factor float64) {
	s := g.damage.Stats
	child := s["ChildFuseSeconds"]
	// Стоимость оплачивается один раз при броске, до подрыва и разделения.
	heat := 0.
	if f.bolts.spendHeat(s["ClusterHeatCost"]) && s["ClusterHeatConsumed"] == 0 {
		heat = s["ClusterHeatFirePct"]
	}
	f.placeGrenade(g, pendingGrenade{group: g, launched: f.now, at: f.now + s["GrenadeFuseSeconds"] - child, factor: factor, childFuse: child, heatFire: heat})
}

func (f *fight) grenadeBoundary(limit float64) float64 {
	for _, v := range f.grenades {
		limit = min(limit, v.at)
	}
	return limit
}

func (f *fight) explodeGrenades(trigger bool) {
	if len(f.grenades) == 0 {
		return
	}
	active := f.grenades
	f.grenades = nil
	for _, v := range active {
		if !trigger && v.at > f.now+1e-9 {
			f.grenades = append(f.grenades, v)
			continue
		}
		f.explodeGrenade(v, trigger)
	}
}

func (f *fight) explodeGrenade(v pendingGrenade, trigger bool) {
	g := v.group
	if trigger {
		g.detonations++
	}
	if v.mini {
		g.cluster.hit.temporaryFire = v.heatFire
		g.fireCluster(f, v.factor)
		g.cluster.hit.temporaryFire = 0
		return
	}
	// Досрочный подрыв родителя только запускает запал малой гранаты.
	// Один выстрел не может подорвать ещё не появившийся снаряд.
	if v.childFuse > 0 {
		v.at = f.now + v.childFuse
		v.childFuse = 0
		f.grenades = append(f.grenades, v)
		return
	}
	s := g.damage.Stats
	g.temporaryFire = v.heatFire
	defer func() { g.temporaryFire = 0 }()
	stopped := math.Floor(max(0, f.now-v.launched) * 2)
	v.factor *= 1 + min(s["StoppedGrenadeCap"], stopped*s["StoppedGrenadePerStep"])/100
	f.grenadeBlast(g, v.factor)
	if g.effects.grenade.take(g.bonus("DoubleGrenadeChance")/100) > 0 {
		f.grenadeBlast(g, v.factor)
	}
}

func (f *fight) grenadeBlast(g *damageGroup, factor float64) {
	f.scrap.drop(f.now, 1)
	f.strikeOnce(g, factor)
	if g.damage.Stats["OilDurationMS"] > 0 {
		f.spillOil(g)
	}
	if g.cluster != nil {
		f.grenades = append(f.grenades, pendingGrenade{group: g, at: f.now + g.damage.Stats["MiniFuseSeconds"], launched: f.now, factor: factor, mini: true, heatFire: g.temporaryFire})
	}
}

func (g *damageGroup) reportGrenade(s map[string]float64, prefix string, seconds float64) {
	if g.grenade == nil {
		return
	}
	g.grenade.refill(seconds, g.damage.Stats)
	s[prefix+"GrenadeExplosions"] = g.strikes
	s[prefix+"GrenadeDetonations"] = g.detonations
	s[prefix+"GrenadesPending"] = max(0, g.uses-g.strikes)
	s[prefix+"UsesRemaining"] = float64(g.grenade.stock)
	s[prefix+"GrenadeFuseSeconds"] = g.damage.Stats["GrenadeFuseSeconds"]
}

func grenadeTip(add func(string), id string, level int) {
	if a, ok := clientmeta.Grenade(id); ok {
		add(fmt.Sprintf("Запал — %g с · запас применений — %d", a.Parts[0].Stats["base_skill_detonation_time"]/1000, a.Cooldown[level][0]))
	}
}

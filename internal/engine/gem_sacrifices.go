package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const (
	feast          = "FeastOfFleshPlayer"
	bloodRage      = "BloodRagePlayer"
	bloodSacrifice = "BloodSacrificePlayer"
	hollowShell    = "HollowShellPlayer"
)

type feastRecovery struct {
	start, end, life, mana float64
}

func (g *damageGroup) prepareSacrifice(r *calculation.Result) {
	if g.rite == nil {
		return
	}
	s := g.damage.Stats
	switch g.rite.id {
	case selfSacrificeAction:
		s["LifeSacrifice"] = math.Floor(s["Life"] * g.rite.value("self_sacrifice_%_of_maximum_life_to_sacrifice") / 100)
		if s["EnergyShield"] <= 0 {
			missing(r, g.id, "Для Самопожертвования нужен ненулевой максимум энергетического щита.")
		}
	case bloodRage:
		cost := clientmeta.Actions(g.id)[0].Root.Timing(g.rite.level).Cost
		if s["BaseLifeCost"] == 0 || s["LifeCostUnknown"] > 0 {
			s["LifeCost"] = max(s["LifeCost"], cost["Life"])
		}
		assumption(r, g.id, "Ярость тратится целиком. Дробный шанс получить заряд накапливается до целого успеха.")
	case bloodSacrifice:
		s["LifeSacrifice"] = math.Floor(s["Life"] * g.rite.value("blood_sacrament_life_%_to_sacrifice") / 100)
		assumption(r, g.id, "Цель остаётся в присутствии. Удары атак вызывают кровотечение, осквернённая кровь расходуется последующими ударами.")
	case hollowShell:
		s["ShellWardRequired"] = clientmeta.Actions(g.id)[0].Root.Timing(g.rite.level).Cost["Ward"]
		assumption(r, g.id, "Защита союзника считается отдельно от личной защиты. Повторный импульс для той же цели ограничен перезарядкой.")
	}
}

func (f *fight) hasRiteResources(g *damageGroup) bool {
	switch g.rite.id {
	case refutationAction:
		return *f.chainState.pool(f) >= max(1, g.damage.Stats["RefutationMinimum"])
	case jadeAction:
		return f.jadeReady()
	case exchangeAction:
		return f.life.current > 0 && f.gems.stats["MaxRunicWard"] > 0
	case feast:
		return f.gems.availableCorpses() > 0
	case hollowShell:
		return *f.chainState.pool(f) >= max(1, g.damage.Stats["ShellWardRequired"])
	case bloodRage:
		return f.rage.current >= 1
	}
	return f.gems.canOffer(g)
}

func (f *fight) useRiteResource(g *damageGroup) {
	a := g.rite
	switch a.id {
	case feast:
		f.eatCorpses(a)
	case hollowShell:
		ward := *f.chainState.pool(f)
		if !f.spendSequenceWard(ward) {
			return
		}
		guard := math.Floor(ward * (a.value("skill_hollow_shell_spent_ward_%_to_grant_as_guard") + a.shellBonus) / 100)
		f.gems.add("HollowShellGuardGranted", guard)
		f.gems.add("HollowShellGuardSeconds", min(f.seconds-f.now, sequenceDuration(g, a.part, a.level)))
		g.ready = max(g.ready, f.now+a.value("hollow_shell_per_target_cooldown_ms")/1000)
	case bloodRage:
		rage := math.Floor(f.rage.current)
		f.rage.spend(rage)
		f.gems.add("BloodRageConsumed", rage)
		gained := g.proc.take(rage * a.value("blood_rage_surpassing_chance_%_to_gain_frenzy_charge_per_rage_consumed") / 100)
		f.charges.grant(f.now, g, frenzy, gained)
	case bloodSacrifice:
		extra := math.Floor(g.damage.Stats["LifeSacrifice"]/100) * a.value("blood_sacrament_duration_ms_+_per_100_life_sacrificed")
		duration := effectSeconds(g.damage.Mods, a.value(effectTime)+extra)
		f.gems.sacramentEnd = f.now + duration
		f.gems.sacramentRate = g.damage.Stats["Life"] * a.value("blood_sacrament_enemies_in_presence_gain_%_of_your_maximum_life_as_corrupted_blood_per_second") / 100
		f.gems.add("SacramentSeconds", min(duration, f.seconds-f.now))
		g.ready = max(g.ready, f.gems.sacramentEnd)
	}
}

func (f *fight) sacramentBleed(g *damageGroup, factor, chance, more float64) float64 {
	if f.gems.sacramentEnd > f.now && clientmeta.HasTag(g.id, "Attack") {
		chance = 100
		if g.drill == nil && g.flask.bleeds == nil && (g.series == nil || g.series.blood == nil) && g.sacrament == nil {
			g.sacrament = &native.BleedSeries{}
		}
	}
	if g.sacrament != nil {
		g.sacrament.Add(g.damage.Scaled(factor), f.now, chance, more)
	}
	return chance
}
func (f *fight) eatCorpses(a *gemRite) {
	n := min(f.gems.availableCorpses(), int(a.value("feast_of_flesh_number_of_corpses")+a.extraCorpses))
	duration := a.value("feast_of_flesh_recovery_duration") / 1000
	if n <= 0 || duration <= 0 {
		return
	}
	f.spendCorpses(n)
	f.gems.add("FeastCorpses", float64(n))
	f.gems.feasts = append(f.gems.feasts, feastRecovery{
		start: f.now, end: f.now + duration,
		life: float64(n) * a.value("feast_of_flesh_recover_X_life_per_corpse_consumed") / duration,
		mana: float64(n) * a.value("feast_of_flesh_recover_X_mana_per_corpse_consumed") / duration,
	})
}

func (t *gemTimeline) feastTick(f *fight, from, to float64) {
	for _, v := range t.feasts {
		span := min(v.end, to) - max(v.start, from)
		if span <= 0 {
			continue
		}
		life, mana := f.life.current, f.mana.current
		if t.stats["LockLife"] == 0 {
			f.life.restore(v.life * span)
		}
		f.mana.restore(v.mana * span)
		t.add("FeastLifeRestored", f.life.current-life)
		t.add("FeastManaRestored", f.mana.current-mana)
		f.air.crossing(mana, f.mana.current, to)
	}
	if t.sacramentEnd > from {
		added := (min(t.sacramentEnd, to) - from) * t.sacramentRate
		t.blood += added
		if t.bloodCap > 0 {
			t.blood = min(t.blood, t.bloodCap)
		}
		t.add("SacramentBloodApplied", added)
	}
}

package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Слияние складывает урон фрагментов до проверки брони, заморозки
// и критического удара. Число выпущенных снарядов не равно числу попавших.
func mergingBolts(m build.Model, r *calculation.Result, a clientmeta.Action, g build.Gem, source string) {
	s := r.Stats
	n := configured(m, "boltFragments", configured(m, "hitsPerUse", 1))
	limit := s["BoltProjectiles"] + r.Modifiers.Resolve("AdditionalProjectiles", nil).Base
	s["MergedFragments"] = max(1, min(n, limit))
	assumption(r, source+".merge", "Фрагменты, попавшие в одну цель, наносят один суммарный удар. Без указания числа попаданий принят один фрагмент. Конус за целью не бьёт её повторно.")
	if a.ID != "IncendiaryShotPlayer" {
		return
	}
	p := a.Parts[0]
	per := p.Stats["incendiary_shot_ignite_duration_+%_final_per_shotgun_pellet_hit"]
	per += a.QualityBonus(g.Quality, "ignite_duration_+%_per_shotgun_pellet_hit")
	r.Modifiers.Add("IgniteDuration", modifier.More, per*s["MergedFragments"], source)
	r.Modifiers.Add("IgniteFaster", modifier.More, p.Stats["active_skill_faster_burn_%_final"], source)
	r.Modifiers.Add("IgniteChance", modifier.More, p.Stats["active_skill_ignite_chance_+%_final"], source)
	s["IncendiaryHeatCost"] = p.Stats["consume_X_heat_on_skill_use"]
	s["HeatedIgnitePct"] = p.Stats["ignite_effect_+%_final_if_heat_is_consumed"]
}

func specialBolt(m build.Model, r *calculation.Result, a clientmeta.Ammunition, g build.Gem, p clientmeta.Part, source string) bool {
	s := r.Stats
	shot := a.Shot
	if shot.Has("Merging") && g.StatSet <= 1 {
		mergingBolts(m, r, shot, g, source)
	}
	switch shot.ID {
	case "FragmentationRoundsPlayer":
		assumption(r, source+".shatter", "Шрапнель требует заморозки перед выстрелом. При попадании заморозка расходуется один раз за весь залп.")
	case "IncendiaryShotPlayer", "PermafrostBoltsPlayer":
		r.Modifiers.Add("FreezeBuildup", modifier.More, p.Value(g.Level, "active_skill_hit_damage_freeze_multiplier_+%_final"), source)
		r.Modifiers.Add("ChillMagnitude", modifier.More, p.Value(g.Level, "active_skill_chill_effect_+%_final"), source)
	case "ShockburstShardsPlayer":
		r.Modifiers.Add("ElectrocuteBuildup", modifier.More, p.Value(g.Level, "active_skill_electrocutes_as_though_dealt_damage_+%_final"), source)
		assumption(r, source+".pulse", "Импульс возникает при попадании по уже шокированной или электризованной цели. Для случайного шока накапливаются доли шанса.")
	case "GalvanicRoundsPlayer":
		beam := shot.Parts[1]
		s["BoltChains"] = beam.Stats["number_of_chains"] + r.Modifiers.Resolve("ChainCount", nil).Base
		assumption(r, source+".beam", "Разряд не повторяет попадание в исходную цель. Если рядом есть штормовые болты, луч переходит на них в пределах числа переходов.")
	case "RapidShotPlayer":
		const key = "maximum_number_of_crossbow_heat_stacks"
		s["HeatLimit"] = math.Floor(p.Value(g.Level, key) + shot.QualityBonus(g.Quality, key))
		assumption(r, source+".heat", "Принята одна единица жара за выстрел без потери между выстрелами. Отклонение от отдачи включено в заданную меткость.")
	case "HighVelocityRoundsPlayer":
		if m.Config["piercedEnemy"].Value == "true" || configured(m, "piercedTargets", 0) > 0 {
			r.Modifiers.Add("Damage.hit", modifier.More, shot.QualityBonus(g.Quality, "active_skill_projectile_damage_+%_final_if_pierced_enemy"), source)
		}
		assumption(r, source+".riven", "При полностью разрушенной броне выбирается усиленный удар. Дополнительный физический урон получают только последующие атаки.")
	default:
		return areaBolt(m, r, shot, g, source)
	}
	s["SpecialBoltLevel"] = float64(g.Level)
	return true
}

func areaBolt(m build.Model, r *calculation.Result, a clientmeta.Action, g build.Gem, source string) bool {
	s := r.Stats
	p := a.Parts[0]
	switch a.ID {
	case "SiegeCascadePlayer":
		const key = "active_skill_damage_+%_final_vs_immobilised_enemies"
		s["SiegeBonusPct"] = p.Value(g.Level, key) + a.QualityBonus(g.Quality, key)
		s["SiegeExplosionDelay"] = configured(m, "siegeExplosionDelay", .5)
		assumption(r, source+".siege", "На выбранную цель падает один болт. Цель остаётся на месте до взрыва. По умолчанию между попаданием и взрывом принято 0,5 с.")
	case "IceShardsPlayer":
		s["IceShardWait"] = configured(m, "iceShardWait", 0)
		s["IceShardChillPct"] = a.Parts[1].Value(g.Level, "active_skill_chill_as_though_damage_+%_final") + a.QualityBonus(g.Quality, "active_skill_chill_as_though_damage_+%_final")
		assumption(r, source+".shard", "После взведения цель наступает на осколок с указанной задержкой. Учитываются срок жизни, лимит осколков и порог усиления.")
	case "PlasmaBlastPlayer":
		s["PlasmaChargeSeconds"] = clientmeta.Level(g.ID, g.Level).AddedTime
		assumption(r, source+".wall", "Зарядка входит во время выстрела. Взрыв от столкновения с преградой поражает цель только при включённом условии.")
	case "StormblastBoltsPlayer":
		r.Modifiers.Add("Penetration.lightning", modifier.Base, a.QualityBonus(g.Quality, "base_reduce_enemy_lightning_resistance_%"), source)
		assumption(r, source+".storm", "Выпущенные болты остаются рядом с целью до истечения срока. Детонатор подрывает все, цепной разряд только доступные для перехода.")
	default:
		return false
	}
	s["SpecialBoltLevel"] = float64(g.Level)
	return true
}

type boltShot struct {
	passive         passiveBolts
	id              string
	secondary       *childAttack
	part            clientmeta.Part
	delay           float64
	projectiles     int
	shards          []float64
	landed          remainder
	skipped, heated float64
}

func (c *Calculator) prepareSpecialBolt(ctx context.Context, m build.Model, g *damageGroup) error {
	s := g.damage.Stats
	level := s["SpecialBoltLevel"]
	if level <= 0 || m.Groups[g.index-1].Gems[0].StatSet > 1 {
		return nil
	}
	ammo, _ := clientmeta.Ammo(g.id)
	a := ammo.Shot
	b := &boltShot{id: a.ID, delay: a.Parts[0].Stats["siege_cascade_fall_time_ms"] / 1000, projectiles: int(min(100, max(1, s["BoltProjectiles"])))}
	g.shot = b
	if s["MergedFragments"] > 0 || b.id == "SiegeCascadePlayer" || b.id == "StormblastBoltsPlayer" || b.id == "IceShardsPlayer" {
		g.damage.Target = singleTarget(g.damage.Target)
	}
	if len(clientmeta.Attacks(g.id)) < 2 || b.id == "PlasmaBlastPlayer" && m.Config["plasmaWall"].Value != "true" {
		return nil
	}
	b.part = a.Parts[1]
	return c.prepareSecondaryHit(ctx, m, g, &b.secondary, b.part.ID, level)
}

func (p *rotationPlan) reportBoltEffects(r *calculation.Result) {
	for _, g := range p.manual {
		if g.shot == nil {
			continue
		}
		g.shot.report(g, r)
	}
	p.fight.bolts.report(r.Stats)
}

func (b *boltShot) report(g *damageGroup, r *calculation.Result) {
	prefix := fmt.Sprintf("Group%d", g.index)
	for _, k := range []string{"MergedFragments", "BoltChains", "HeatLimit", "PlasmaChargeSeconds", "IceShardChillPct"} {
		if n := g.damage.Stats[k]; n > 0 {
			r.Stats[prefix+k] = n
		}
	}
	if b.skipped > 0 {
		r.Stats[prefix+"ExpiredBolts"] = b.skipped
	}
	if b.heated > 0 {
		r.Stats[prefix+"HeatedShots"] = b.heated
	}
	if b.passive.fired > 0 {
		r.Stats[prefix+"HailBoltsFired"] = b.passive.fired
	}
	if b.passive.activations > 0 {
		r.Stats[prefix+"RequiemActivations"] = b.passive.activations
	}
}

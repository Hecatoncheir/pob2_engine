package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Один и тот же параметр у разных частей умения может иметь разную базу.
// Величины для соседних целей не увеличивают число попаданий в основную.
type skillEvent struct {
	clientmeta.Action
	gem    build.Gem
	part   clientmeta.Part
	source string
}

func (e skillEvent) value(key string) float64 {
	return e.part.Value(e.gem.Level, key) + e.QualityBonus(e.gem.Quality, key)
}

func eventParameters(m build.Model, r *calculation.Result, g build.Gem, source string) {
	actions := clientmeta.Actions(g.ID)
	if len(actions) != 1 || len(actions[0].Root.Parts) == 0 {
		return
	}
	a := actions[0].Root
	e := skillEvent{a, g, a.Parts[0], source}
	switch a.ID {
	case "DarkPactPlayer":
		e.darkPact(m, r)
	case "HexblastPlayer":
		e.hex(m, r)
	case "CrushingEarthPlayer":
		e.earth(m, r)
	case "CandlemakersIncineratePlayer":
		e.torrent(r)
	case "EmberFusilladePlayer", "ScatteringCalamityPlayer":
		e.embers(m, r)
	case "PowerSiphonPlayer":
		e.siphon(r)
		prepareCull(m, r)
	case "DetonateLivingPlayer":
		e.explosion(m, r)
	default:
		e.dimensions(m, r)
	}
}

func (e skillEvent) dimensions(m build.Model, r *calculation.Result) {
	s := r.Stats
	switch e.ID {
	case "SoulExtractionPlayer":
		s["ConeDegrees"] = min(360, e.value("active_skill_cone_angle")*(1+e.value("blight_cone_angle_+%")/100))
	case "CoilingBoltsPlayer":
		s["SplitTargets"] = math.Floor(e.value("projectile_number_to_split"))
	case "ExsanguinatePlayer":
		s["BloodTendrils"] = math.Floor(e.value("blood_tendrils_beam_count"))
	case "GrimPillarsPlayer":
		s["PillarsPerCast"] = min(e.value("base_number_of_grim_pillars_allowed"), math.Floor(e.value("grim_pillars_number_of_pillars_to_create")))
	case "DuplicityPlayer":
		life := r.Modifiers.Resolve("ShadeLife", nil)
		life.Increased += e.value("shade_maximum_life_+%")
		s["DuplicityShadeLife"] = life.Apply(e.value("skill_shade_base_maximum_life"), modifier.Floor)
	case "FreezingShardsPlayer":
		s["ShardProjectiles"] = max(1, math.Floor(e.value("base_number_of_projectiles")+r.Modifiers.Resolve("AdditionalProjectiles", nil).Base))
		r.Modifiers.Add("FreezeBuildup", modifier.More, e.value("active_skill_hit_damage_freeze_multiplier_+%_final"), e.source)
	default:
		e.hitConditions(m, r)
	}
}

func (e skillEvent) hitConditions(m build.Model, r *calculation.Result) {
	switch e.ID {
	case "SolarOrbPlayer":
		if m.Config["enemyIgnited"].Value == "true" {
			r.Modifiers.Add("Damage.hit", modifier.More, e.value("active_skill_damage_+%_final_vs_burning_enemies"), e.source)
		}
	case "GeyserPlayer":
		r.Modifiers.Add("ChillMagnitude", modifier.More, e.value("active_skill_chill_effect_+%_final"), e.source)
		r.Modifiers.Add("FreezeBuildup", modifier.More, e.value("active_skill_hit_damage_freeze_multiplier_+%_final"), e.source)
	case "ArtilleryBallistaPlayer":
		children := clientmeta.Actions(e.gem.ID)[0].Linked
		if len(children) != 1 || len(children[0].Parts) == 0 {
			return
		}
		e.Action, e.part = children[0], children[0].Parts[0]
		e.pin(r)
	case "BoneCagePlayer":
		e.pin(r)
	default:
		e.relatedEvents(m, r)
	}
}

func (e skillEvent) pin(r *calculation.Result) {
	r.Modifiers.Add("PinPhysical", modifier.Base, 1, e.source)
	r.Modifiers.Add("PinBuildup", modifier.More, e.value("active_skill_pins_as_though_dealt_damage_+%_final"), e.source)
	if !r.Modifiers.Resolve("CannotPin", nil).Known {
		r.Stats["CanPin"] = 1
	}
}

func (e skillEvent) hex(m build.Model, r *calculation.Result) {
	pct := configured(m, "hexElapsedPct", 0)
	if pct < 50 || pct >= 100 || m.Config["enemyCursedByYou"].Value == "false" {
		return
	}
	r.Modifiers.Add("Damage", modifier.More, e.value("hexblast_damage_+%_final_while_curse_is_50%_expired"), e.source)
	r.Modifiers.Add("SkillArea", modifier.More, e.value("hexblast_area_of_effect_+%_final_while_curse_is_50%_expired"), e.source)
	assumption(r, e.source, "Перед каждым взрывом на цели предполагается новое проклятие с заданной долей прошедшего времени.")
}

func (e skillEvent) earth(m build.Model, r *calculation.Result) {
	extra := r.Modifiers.Resolve("AdditionalProjectiles", nil).Base
	limit := math.Floor(e.value("crushing_earth_max_stages") + extra*e.value("crushing_earth_max_stages_per_additional_projectile"))
	stages := min(limit, configured(m, "earthStages", 0))
	r.Stats["EarthStageLimit"] = limit
	r.Stats["EarthStages"] = stages
	r.Modifiers.Add("Damage", modifier.More, stages*e.value("crushing_earth_damage_+%_final_per_stage"), e.source)
	r.Modifiers.Add("SkillArea", modifier.More, stages*e.value("crushing_earth_area_of_effect_+%_final_per_stage"), e.source)
	r.Modifiers.Add("StunBuildup", modifier.More, stages*e.value("crushing_earth_stun_buildup_+%_final_per_stage"), e.source)
	assumption(r, e.source, "Оценено попадание при выбранном числе стадий. Время подготовки камня задаётся отдельно от величины удара.")
}

func (e skillEvent) embers(m build.Model, r *calculation.Result) {
	limit := e.value("blazing_cluster_maximum_number_of_projectiles_allowed")
	previous := min(max(0, limit-1), configured(m, "embersFired", 0))
	bonus := previous * e.value("ember_fusillade_damage_+%_final_per_ember_fired")
	r.Stats["EmberLimit"] = limit
	r.Stats["EmberMorePct"] = bonus
	r.Modifiers.Add("Damage", modifier.More, bonus, e.source)
	assumption(r, e.source, "Рассчитан один выбранный сгусток. Попадания остальных сгустков в ту же цель не предполагаются.")
}

func (e skillEvent) explosion(m build.Model, r *calculation.Result) {
	if len(e.Parts) < 2 {
		return
	}
	e.part = e.Parts[1]
	pct := e.value("corpse_explosion_monster_life_permillage_physical") / 10
	r.Stats["LivingExplosionLifePct"] = pct
	r.Stats["NearbyLivingPhysicalBase"] = configured(m, "enemyLife", 0) * pct / 100
}

func (e skillEvent) siphon(r *calculation.Result) {
	r.Modifiers.Add("IntrinsicCullStrike", modifier.Base, 1, e.source)
	r.Modifiers.Add("Cull", modifier.Base, 1, e.source)
	r.Stats["SiphonExtraChargeChance"] = min(100, e.value("chance_to_gain_1_more_charge_%"))
}

func (e skillEvent) torrent(r *calculation.Result) {
	r.Stats["TorrentLimit"] = math.Floor(e.value("incinerate_maximum_stages"))
	r.Stats["TorrentInterval"] = e.value("incinerate_gain_stage_every_x_ms") / 1000
	r.Stats["TorrentStageMore"] = e.value("incinerate_damage_+%_final_per_stage")
}

type channelHeat struct {
	start, last float64
	active      bool
}

func (c *channelHeat) strike(f *fight, s map[string]float64) float64 {
	interval := s["TorrentInterval"]
	if interval <= 0 {
		return 1
	}
	if !c.active || f.now-c.last > 1/max(s["Speed"], 0.01)+timeEpsilon {
		c.start, c.active = f.now, true
	}
	c.last = f.now
	n := min(s["TorrentLimit"], math.Floor((f.now-c.start+timeEpsilon)/interval))
	f.gems.stats["TorrentPeakStages"] = max(f.gems.stats["TorrentPeakStages"], n)
	return 1 + n*s["TorrentStageMore"]/100
}

func (e skillEvent) relatedEvents(m build.Model, r *calculation.Result) {
	s := r.Stats
	switch e.ID {
	case "MoltenBlastPlayer":
		s["MoltenExposureChance"] = e.value("inflict_exposure_on_hit_%_chance")
	case "SnapPlayer":
		s["SnapExtraChance"] = e.value("chance_%_to_spawn_another_infusion_remnant")
	case "EntanglePlayer":
		s["EntangleExtraChance"] = e.value("skill_additional_fissure_chance_%")
	case "MomentOfVulnerabilityPlayer":
		s["VisageSharePct"] = e.value("time_rip_damage_share_%")
		s["VisageTransferredDamage"] = configured(m, "visageDamage", 0) * s["VisageSharePct"] / 100
	case "BloodRagePlayer":
		s["BloodRageDamageIfSpentPct"] = e.value("damage_+%_if_consumed_frenzy_charge_recently")
	}
}

func (f *fight) skillAfterHit(g *damageGroup) {
	s := g.damage.Stats
	if pct := s["MoltenExposureChance"]; pct > 0 {
		chance := 1 - math.Pow(1-min(1, pct/100), g.damage.ExpectedHits())
		f.hazards.exposures = append(f.hazards.exposures, burnWindow{f.now + 4, chance})
		f.gems.add("MoltenExposureExpected", chance)
	}
	if pct, ok := s["SnapExtraChance"]; ok {
		f.gems.add("SnapRemnants", 1+g.skillProcs.take(pct/100))
	}
	if pct, ok := s["EntangleExtraChance"]; ok {
		f.gems.add("EntangleFissuresCreated", 1+g.skillProcs.take(pct/100))
	}
}

// Для заданного среза боя берём один наибольший бонус среди включённых
// копий. Состояние расхода заряда задаётся отдельно от наличия камня.
func bloodRageBuff(m build.Model, r *calculation.Result) {
	if m.Config["frenzySpent"].Value != "true" {
		return
	}
	bonus := 0.
	for _, group := range m.Groups {
		if !included(group, true) {
			continue
		}
		g := group.Gems[0]
		if g.ID != "Metadata/Items/Gems/SkillGemBloodRage" {
			continue
		}
		a := clientmeta.Actions(g.ID)[0].Root
		bonus = max(bonus, a.QualityBonus(g.Quality, "damage_+%_if_consumed_frenzy_charge_recently"))
	}
	if bonus > 0 {
		r.Modifiers.Add("Damage", modifier.Increase, bonus, bloodRage)
		r.Stats["BloodRageDamageIncreasedPct"] = bonus
	}
}

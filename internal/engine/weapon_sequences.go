package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
	"slices"
)

// Отдельное попадание не является повторным применением. Оно не расходует
// ресурсы и не увеличивает счётчик применений основного умения.
type weaponSequence struct {
	noDetonation        bool
	landed              remainder
	hits, collapse      int
	contact             float64
	missFinal, engulfed bool
}

func hasWeaponSequence(id string) bool {
	if seriesTerrain(id) || distantAttack(id) {
		return true
	}
	switch id {
	case "FrozenLocusExplodePlayer", earthrendAction, rainSteelAction, "ShieldChargePlayer", "ShieldThrowPlayer", "ResonatingShieldPlayer":
		return true
	case "RapidAssaultPlayer", bloodHunt, "GlacialCascadePlayer", "SiphoningStrikePlayer":
		return true
	case "WhirlingSlashPlayer", "WhirlwindLancePlayer", "TwisterPlayer", "BladeConduitPlayer", "ThunderousLeapPlayer":
		return true
	case "ShadowExtractionPlayer", "WhirlingBladesPlayer", "EtherealKnivesPlayer":
		return true
	}
	return false
}

func sequenceStats(r *calculation.Result, skill build.Gem, source, id string) {
	p := clientmeta.Actions(skill.ID)[0].Root.Parts[0]
	val := func(key string) float64 { return p.Value(skill.Level, key) }
	switch id {
	case "FrozenLocusExplodePlayer":
		p = clientmeta.Actions(skill.ID)[0].Root.Parts[1]
		r.Modifiers.Add("FreezeBuildup", modifier.More, val("active_skill_hit_damage_freeze_multiplier_+%_final"), source)
	case "ThunderousLeapPlayer":
		r.Modifiers.Add("ShockChance", modifier.More, val("active_skill_shock_chance_+%_final"), source)
		root := clientmeta.Actions(skill.ID)[0].Root
		r.Stats["ThunderousLeapGroundChance"] = min(100, root.QualityBonus(skill.Quality, leapGround))
	case "SiphoningStrikePlayer":
		r.Modifiers.Add("CannotShock", modifier.Base, 1, source)
		r.Modifiers.Add("StunBuildup", modifier.More, val("active_skill_hit_damage_stun_multiplier_+%_final"), source)
	case "GlacialCascadePlayer":
		r.Stats["CannotFreeze"] = 1
		r.Modifiers.Add("CannotFreeze", modifier.Base, 1, source)
	case bloodHunt:
		if p.Has("cannot_cause_bleeding") {
			r.Modifiers.Add("CannotBleed", modifier.Base, 1, bloodHuntSkewer)
		}
	case "EtherealKnivesPlayer", "WhirlingBladesPlayer":
		r.Modifiers.Add("SupportImpales", modifier.Base, val("inflict_impale_X_times_on_hit"), source)
		r.Modifiers.Add("ImpaleMagnitude", modifier.More, val("active_skill_impale_magnitude_+%_final"), source)
	case "TwisterPlayer":
		r.Modifiers.Add("BlindChance", modifier.Base, val("attacks_chance_to_blind_on_hit_%"), source)
	}
}

func (a *attackSeries) setupSequence(m build.Model, g *damageGroup, r *calculation.Result, parts []clientmeta.Part) {
	if !hasWeaponSequence(a.id) {
		return
	}
	a.sequence = &weaponSequence{}
	if a.setupTerrain(m, g, r, parts) {
		return
	}
	if pillarAttack(a.id) {
		return
	}
	if distantAttack(a.id) {
		a.setupDistant(m, g, r, parts)
		return
	}
	a.sequence.setup(m, g, a, r)
	if a.other.Damage[a.level] <= 0 || g.blades != nil {
		return
	}
	if a.id == "ShieldChargePlayer" {
		a.follow = &followup{normal: g.shieldCone()}
		return
	}
	a.follow = &followup{normal: g.areaFollowup(a.other)}
	a.setupRapid(g, parts)
}
func (a *attackSeries) setupRapid(g *damageGroup, parts []clientmeta.Part) {
	if a.id == "RapidAssaultPlayer" && len(parts) > 2 {
		a.follow.charged = g.areaFollowup(parts[2])
		for _, hit := range []*damageGroup{a.follow.normal, a.follow.charged} {
			hit.damage.Mods.Add("BleedChance", modifier.Base, a.other.Value(a.level, "base_chance_to_inflict_bleeding_%"), a.id)
		}
		// Кровотечение последнего укола и взрыва не складывается.
	}
}

func (q *weaponSequence) setup(m build.Model, g *damageGroup, a *attackSeries, r *calculation.Result) {
	source := "attack." + a.id
	switch a.id {
	case "RapidAssaultPlayer":
		assumption(r, source, "За одну оплату в момент завершения серии учтены пять обычных уколов и шестой с кровотечением. Наконечники взрывает только другое умение с детонацией.")
	case "GlacialCascadePlayer":
		q.hits = int(min(a.part.Stats["upheaval_number_of_spikes"], configured(m, "cascadeSpikes", 1)))
		q.missFinal = m.Config["missFinalSpike"].Value == "true"
		assumption(r, source, "По умолчанию цель задевают один обычный всплеск и завершающий шип. Только последний расходует заморозку.")
	case "SiphoningStrikePlayer":
		assumption(r, source, "Шок расходуется при попадании один раз. Для повторной волны нужен новый шок. В общей оценке получаемого урона эффект шока усредняется.")
	case bloodHunt:
		assumption(r, source, "Проверяется запас до пронзания. Взрыв расходует этот запас и снимает прежнее кровотечение. Дополнительная потеря здоровья показана отдельно от урона попадания.")
	case "ThunderousLeapPlayer":
		jumpSpeed(g.damage.Stats, a.part.Stats["skill_minimum_use_time_ms"])
		assumption(r, source, "Ударная волна задевает цель один раз при приземлении. Если детонация включена, цель остаётся на возникшей заряженной земле. Шанс накапливается до целого срабатывания.")
		q.noDetonation = m.Config["skipLeapDetonation"].Value == "true"
	case "BladeConduitPlayer":
		assumption(r, source, "Цель остаётся на шокированной земле после взрыва. Перекрывающиеся участки продлевают действие без сложения эффекта.")
	case "TwisterPlayer":
		q.contact = configured(m, "twisterContact", math.Inf(1))
		assumption(r, source, "Первый контакт происходит при создании смерча. Выход из области обрывает последующие попадания. Стихийная поверхность не задана.")
	case "WhirlwindLancePlayer", "WhirlingSlashPlayer":
		q.collapse = int(configured(m, "windCollapse", 0))
		assumption(r, source, "При отсутствии пересечения вихрь сохраняется для Смерча. При заданном пересечении цель остаётся внутри взрыва.")
	case "ShadowExtractionPlayer":
		q.engulfed = m.Config["targetEngulfed"].Value == "true"
		assumption(r, source, "Оба взмаха задевают одну цель. Удар тени требует поглощения тьмой и расходует его.")
	case "WhirlingBladesPlayer", "EtherealKnivesPlayer":
		q.prepareKnives(g, a, r)
	}
}

func (f *fight) weaponSequence(g *damageGroup, a *attackSeries, factor float64) {
	if seriesTerrain(a.id) {
		f.terrainStrike(g, a, factor)
		return
	}
	if distantAttack(a.id) {
		f.distantStrike(g, a, factor)
		return
	}
	q := a.sequence
	switch a.id {
	case earthrendAction, rainSteelAction:
		f.createPillars(g, factor)
	case "ShieldChargePlayer":
		f.shieldImpact(g, a, factor)
	case "ShieldThrowPlayer":
		f.throwShield(g, a, factor)
	case "RapidAssaultPlayer":
		f.rapidAssault(g, a, factor)
	case "GlacialCascadePlayer":
		f.cascadeSpike(g, a, factor)
	case bloodHunt:
		f.bloodHunt(g, a, factor)
	case "SiphoningStrikePlayer":
		f.strikeOnce(g, factor)
		if q.landed.take(g.damage.ExpectedHits()) >= 1 {
			f.siphonStrike(g, a, factor)
		}
	case "BladeConduitPlayer", "ThunderousLeapPlayer":
		f.strikeOnce(g, factor)
		f.placeShockedGround(g, a)
	case "TwisterPlayer":
		f.twister(g, a, factor)
	case "WhirlingSlashPlayer", "WhirlwindLancePlayer":
		f.strikeOnce(g, factor)
		f.createWind(g, a, factor)
	default:
		f.strikeOnce(g, factor)
	}
}

func sequenceDuration(g *damageGroup, p clientmeta.Part, level int) float64 {
	ms := p.Value(level, effectTime)
	if ms > 0 {
		ms += g.damage.Stats["QualityEffectDurationMs"]
	}
	return effectSeconds(g.damage.Mods, ms)
}

func (f *fight) siphonStrike(g *damageGroup, a *attackSeries, factor float64) {
	if a.follow == nil || f.gems.shockUntil <= f.now+timeEpsilon {
		return
	}
	f.scavengeShards()
	f.gems.shockUntil = 0
	f.bolts.shockUntil = 0
	f.charges.grant(f.now, g, power, 1)
	f.gems.add("SiphonedShocks", 1)
	f.followupHit(g, a.follow.normal, factor)
}

func (f *fight) cascadeSpike(g *damageGroup, a *attackSeries, factor float64) {
	for range a.sequence.hits {
		f.strikeOnce(g, factor)
	}
	if a.sequence.missFinal || a.follow == nil {
		return
	}
	frozen := f.frost.until > f.now+timeEpsilon || f.gems.initialFreeze && !f.usedInitialFreeze
	if frozen && a.sequence.landed.take(g.damage.ExpectedHits()) >= 1 {
		f.takeGemFreeze()
		factor *= 1 + a.other.Value(a.level, "consume_enemy_freeze_to_gain_damage_+%_final")/100
		f.gems.add("CascadeFreezesConsumed", 1)
	}
	f.followupHit(g, a.follow.normal, factor)
}

type spearTip struct {
	owner           *damageGroup
	expires, factor float64
}

func (f *fight) rapidAssault(g *damageGroup, a *attackSeries, factor float64) {
	f.strikeOnce(g, factor)
	for range 4 {
		f.extraStrike(g, factor)
	}
	if a.follow == nil || a.follow.charged == nil {
		return
	}
	f.followupHit(g, a.follow.normal, factor)
	if a.sequence.landed.take(a.follow.normal.damage.ExpectedHits()) < 1 {
		return
	}
	limit := int(a.other.Value(a.level, "rapid_assault_attached_spear_limit"))
	if limit <= 0 {
		return
	}
	f.expireTips()
	n := 1 + int(a.extraObject.take(g.damage.Stats["ExtraSpearChance"]/100))
	for range n {
		f.gems.tips = append(f.gems.tips, spearTip{g, f.now + sequenceDuration(g, a.other, a.level), factor})
	}
	f.gems.tips = f.gems.tips[max(0, len(f.gems.tips)-limit):]
	f.gems.add("RapidAssaultTips", float64(n))
}

func (f *fight) expireTips() {
	f.gems.tips = slices.DeleteFunc(f.gems.tips, func(t spearTip) bool { return t.expires <= f.now+timeEpsilon })
}
func (f *fight) detonateTips(trigger *damageGroup) {
	if len(f.gems.tips) == 0 {
		return
	}
	f.expireTips()
	tips := f.gems.tips
	f.gems.tips = nil
	for _, tip := range tips {
		if trigger == tip.owner {
			f.gems.tips = append(f.gems.tips, tip)
			continue
		}
		f.gems.add("RapidAssaultDetonations", 1)
		f.followupHit(tip.owner, tip.owner.series.follow.charged, tip.factor)
	}
}

const leapGround = "thunderous_leap_%_chance_for_shocked_ground_when_detonating"

func (f *fight) placeShockedGround(g *damageGroup, a *attackSeries) {
	duration := sequenceDuration(g, a.part, a.level)
	if a.id == "ThunderousLeapPlayer" {
		if a.sequence.noDetonation {
			return
		}
		chance := g.damage.Stats["ThunderousLeapGroundChance"] / 100
		f.gems.add("ThunderousLeapExpectedGrounds", chance)
		if a.sequence.landed.take(chance) < 1 {
			return
		}
		f.gems.add("ThunderousLeapGrounds", 1)
		// KeywordPopups, Shocked Ground. Базовое время поверхности — 6 секунд.
		duration = effectSeconds(g.damage.Mods, 6000)
	}
	f.gains.shocked.start(f.now, f.seconds, duration*1000, 1)
}

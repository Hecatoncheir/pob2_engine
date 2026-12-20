package engine

import (
	"maps"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func describeMutewind(r *calculation.Result, g build.Gem) {
	if g.ID != "Metadata/Items/Gems/SkillGemTempestOfTheMutewind" {
		return
	}
	chains := clientmeta.Actions(g.ID)
	if len(chains) != 1 || len(chains[0].Root.Parts) == 0 {
		return
	}
	a := chains[0].Root
	p := a.Parts[0]
	durability := p.Value(g.Level, "tempest_of_the_mutewind_base_durability") + r.Modifiers.Resolve("AdditionalObjectUses", nil).Base
	cost := p.Value(g.Level, "tempest_of_the_mutewind_durability_consumed_by_slams")
	r.Stats["MutewindDurability"] = durability
	r.Stats["MutewindSlamHitCost"] = cost
	if cost > 0 {
		r.Stats["MutewindMaxSlamsNoOtherHits"] = math.Floor(durability / cost)
	}
	r.Stats["MutewindCopyRange"] = p.Value(g.Level, "tornado_shot_projectile_range") / 10
	r.Stats["MutewindSlamDelaySeconds"] = p.Value(g.Level, "mutewind_slam_trigger_delay_ms") / 1000
	r.Stats["MutewindQualityColdPct"] = a.QualityBonus(g.Quality, "tempest_of_the_mutewind_projectile_added_cold_damage_%_of_weapon_damage")
}

const tempestCopy = "MutewindProjectileCopy"

func (p *rotationPlan) prepareTempestCopies(m build.Model, r *calculation.Result) {
	index := int(configured(m, "objectProjectileGroup", 0))
	for _, g := range p.manual {
		if g.rite == nil || g.rite.id != snowAction || g.payload == nil {
			continue
		}
		p.connectTempest(g, r, index, index > 0 && m.Config["objectProjectileRate"].Value == "")
	}
}

func (p *rotationPlan) connectTempest(g *damageGroup, r *calculation.Result, index int, byCast bool) {
	s := g.damage.Stats
	if !byCast && s["ObjectMissiles"] <= 0 {
		return
	}
	source := p.externalShot(index)
	if source == nil {
		s["ObjectMissiles"] = 0
		missing(r, "objectProjectileGroup", "Для копирования выберите одну группу с выстрелом из лука, самострела, броском копья или чарами со снарядами. Без источника учтены только сотрясения.")
		return
	}
	r.Stats["MutewindCopySourceGroup"] = float64(source.index)
	g.prepareTempestCopy(source)
	if byCast {
		g.payload.projectiles = source
		assumption(r, "rotation.tempest.source", "Один прямой невозвращающийся снаряд пересекает бурю при каждом завершённом применении выбранной группы. Повторы и вторичные попадания новых копий не создают.")
	} else {
		assumption(r, "rotation.tempest.source", "Указанная частота прямых пролётов через бурю заменяет события применения умения выбранной группы.")
	}
	assumption(r, "rotation.tempest", "Копия летит по прямой до цели или до предела дальности без повторного расхода ресурсов. В конце полёта происходит взрыв. Бонус качества берётся от среднего физического урона брошенного оружия.")
}

func (p *rotationPlan) externalShot(index int) *damageGroup {
	var only *damageGroup
	for _, g := range p.manual {
		if index > 0 && g.index != index {
			continue
		}
		if !vortexAmmo(g) && !tempestSpell(g) {
			continue
		}
		// Несколько подходящих источников требуют явного выбора.
		if only != nil {
			return nil
		}
		only = g
	}
	return only
}

// В отличие от вихря буря копирует и прямые снаряды чар.
// Из вторичного взрыва и области вокруг героя снаряд не создаётся.
func tempestSpell(g *damageGroup) bool {
	return !g.automatic && !g.minion && clientmeta.HasTag(g.id, "Spell") &&
		clientmeta.HasTag(g.id, "Projectile") && clientmeta.HasTag(g.id, "ProjectilesFromUser") &&
		clientmeta.HasTag(g.id, "Hit") && g.damage.Stats["AverageDamage"] > 0
}

func (g *damageGroup) prepareTempestCopy(source *damageGroup) {
	d := source.damage
	d.Target = singleTarget(d.Target)
	d.Stats = maps.Clone(d.Stats)
	s := g.damage.Stats
	kind := "projectileAttack"
	if tempestSpell(source) {
		kind = "projectileSpell"
	}
	weapon := (s["WeaponPhysicalMin"] + s["WeaponPhysicalMax"]) / 2
	raw := weapon * s["MutewindQualityColdPct"] / 100
	if raw > 0 {
		amount := d.Mods.Resolve("Damage", native.HitScope(kind, "cold"))
		amount.Base = 0
		added := amount.Apply(raw, modifier.Exact) * (1 + d.Stats["CritChance"]*d.Stats["CritBonus"]/10000)
		d.Stats["ColdAverage"] += added
		d.Stats["AverageDamage"] += added
		d.Stats["HitDPS"] += added * d.ExpectedHits()
	}
	hit := &damageGroup{id: tempestCopy, index: g.index, automatic: true, grantedAttack: kind == "projectileAttack", damage: d}
	child := &childAttack{hit: hit}
	g.payload.attacks[tempestCopy] = child
	g.children = append(g.children, child)
}

// Если снаряд не долетел, ледяной взрыв на пределе дальности
// ещё может задеть цель краем области. Сотрясения от этого не зависят.
func (g *damageGroup) tempestMissile(f *fight, at float64) {
	s := g.damage.Stats
	distance := s["MutewindCopyDistance"]
	g.launchPayloadAt(f, tempestCopy, at, distance)
	offset := max(s["ObjectTargetDistance"], distance-s["MutewindCopyRange"])
	g.launchPayloadAt(f, "MutewindTempestSnowballPlayer", at, offset)
}

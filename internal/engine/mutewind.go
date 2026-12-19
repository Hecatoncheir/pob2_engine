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
	durability := p.Value(g.Level, "tempest_of_the_mutewind_base_durability")
	cost := p.Value(g.Level, "tempest_of_the_mutewind_durability_consumed_by_slams")
	r.Stats["MutewindDurability"] = durability
	r.Stats["MutewindSlamHitCost"] = cost
	if cost > 0 {
		r.Stats["MutewindMaxSlamsNoOtherHits"] = math.Floor(durability / cost)
	}
	r.Stats["MutewindSlamDelaySeconds"] = p.Value(g.Level, "mutewind_slam_trigger_delay_ms") / 1000
	r.Stats["MutewindQualityColdPct"] = a.QualityBonus(g.Quality, "tempest_of_the_mutewind_projectile_added_cold_damage_%_of_weapon_damage")
}

const tempestCopy = "MutewindProjectileCopy"

func (p *rotationPlan) prepareTempestCopies(m build.Model, r *calculation.Result) {
	if configured(m, "objectProjectileRate", 0) <= 0 {
		return
	}
	index := int(configured(m, "objectProjectileGroup", 0))
	for _, g := range p.manual {
		if g.rite == nil || g.rite.id != snowAction || g.payload == nil {
			continue
		}
		source := p.externalShot(index)
		if source == nil {
			missing(r, "objectProjectileGroup", "Для копирования внешнего снаряда выберите группу с выстрелом из лука, самострела или броском копья. Взрыв льда учитывается отдельно.")
			continue
		}
		g.prepareTempestCopy(source)
		assumption(r, "rotation.tempest", "Внешний снаряд берёт характеристики выбранной атаки. Считается одно попадание копии в конце полёта без повторного расхода ресурсов. Бонус качества берётся от среднего физического урона брошенного оружия.")
	}
}

func (p *rotationPlan) externalShot(index int) *damageGroup {
	for _, g := range p.manual {
		if g.index == index && vortexAmmo(g) {
			return g
		}
	}
	return nil
}

func (g *damageGroup) prepareTempestCopy(source *damageGroup) {
	d := source.damage
	d.Target = singleTarget(d.Target)
	d.Stats = maps.Clone(d.Stats)
	s := g.damage.Stats
	weapon := (s["WeaponPhysicalMin"] + s["WeaponPhysicalMax"]) / 2
	raw := weapon * s["MutewindQualityColdPct"] / 100
	if raw > 0 {
		amount := d.Mods.Resolve("Damage", native.HitScope("projectileAttack", "cold"))
		amount.Base = 0
		added := amount.Apply(raw, modifier.Exact) * (1 + d.Stats["CritChance"]*d.Stats["CritBonus"]/10000)
		d.Stats["ColdAverage"] += added
		d.Stats["AverageDamage"] += added
		d.Stats["HitDPS"] += added * d.Stats["HitChance"] / 100
	}
	hit := &damageGroup{id: tempestCopy, index: g.index, automatic: true, grantedAttack: true, damage: d}
	child := &childAttack{hit: hit}
	g.payload.attacks[tempestCopy] = child
	g.children = append(g.children, child)
}

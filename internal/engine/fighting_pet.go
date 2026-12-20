package engine

import (
	"fmt"
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const (
	manifestAction = "ManifestWeaponPlayer"
	tameAction     = "TameBeastPlayer"
)

func giganticMinion(a supportAction, _ float64) {
	more("MinionDamage")(a, 20)
	more("MinionLife")(a, 20)
	metric("MinionSizePct")(a, 20)
}
func (c *Calculator) prepareActor(m build.Model, r *calculation.Result, skill build.Gem, source string) bool {
	return c.prepareCompanion(m, r, skill, source) || c.prepareGrantedHit(m, r, skill, source)
}

func (c *Calculator) prepareCompanion(m build.Model, r *calculation.Result, g build.Gem, source string) bool {
	chains := clientmeta.Actions(g.ID)
	if len(chains) != 1 {
		return false
	}
	a := chains[0].Root
	switch a.ID {
	case manifestAction:
		prepareManifest(r, g, c.held(m, "Weapon 1"), a, source)
	case tameAction:
		prepareTame(m, r, g, a, source)
	case mercenaryAction, squireAction:
		prepareHireling(m, r, g, a, source)
	case "SummonBeastPlayer":
		prepareBeast(m, r, g, a, source)
	default:
		return preparePack(m, r, g, a, source)
	}
	return true
}
func prepareTame(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, source string) {
	s := r.Stats
	if m.Config["tamedBeast"].Value == "true" {
		beastAttack(m, r, source)
		return
	}
	s["RiteLevel"] = float64(g.Level)
	r.Modifiers.Add("Seconds", modifier.Base, a.Timing(g.Level).Cast, source)
	addCastTime(r, g.ID, source)
	if m.Config["rareBeast"].Value == "true" {
		s["BeastTarget"] = 1
		s["BeastKillAt"] = configured(m, "beastKillSeconds", 0)
	} else {
		missing(r, source, "Для поимки выберите редкого зверя или укажите параметры приручённого спутника.")
	}
	s["TameDuration"] = (a.Parts[0].Value(g.Level, "base_skill_effect_duration") + a.QualityBonus(g.Quality, "base_skill_effect_duration")) / 1000
	assumption(r, source, "Камень без пойманного зверя замедляет редкого зверя. Убийство в этом окне отмечает поимку. Для боя с уже пойманным спутником выберите соответствующее условие.")
}
func (f *fight) captureBeast(g *damageGroup) {
	s := g.damage.Stats
	g.ready = f.seconds
	f.gems.add("BeastsCaptured", 0)
	f.gems.add("BeastHinderSeconds", 0)
	if s["BeastTarget"] == 0 {
		return
	}
	end := f.now + s["TameDuration"]
	kill := s["BeastKillAt"]
	if kill > 0 && kill < f.now {
		return
	}
	if kill > 0 && kill <= min(f.seconds, end) {
		end = kill
		f.gems.add("BeastsCaptured", 1)
	}
	f.gems.add("BeastHinderSeconds", min(f.seconds, end)-f.now)
	f.gems.stats["BeastHinderPct"] = g.rite.value("tame_beast_hinder_%")
}
func weaponEchoKind(w equipment) string {
	for _, kind := range []string{"mace", "spear", "dagger", "talisman", "staff", "sword"} {
		if !w.matchesWeapon(kind) {
			continue
		}
		if kind == "sword" && strings.Contains(w.definition.ID, "TwoHandSwords/") {
			return "two_hand_sword"
		}
		return kind
	}
	return ""
}
func prepareManifest(r *calculation.Result, g build.Gem, w equipment, a clientmeta.Action, source string) {
	s := r.Stats
	s["CompanionGroup"] = 1
	s["ManifestWeapon"] = 1
	kind := weaponEchoKind(w)
	if kind == "" {
		if w.weapon != nil && w.matchesWeapon("axe") {
			warn(r, source, "В таблице Призыва оружия нет отдельной атаки топора.")
			return
		}
		missing(r, source, "Для Призыва оружия экипируйте в правую руку оружие ближнего боя с известным уроном.")
		return
	}
	s["Echo."+kind] = 1
	s["PetAttackSeconds"] = 1 / w.weapon.Speed
	s["PetPhysical"] = (w.weapon.Min + w.weapon.Max) / 2
	s["PetCrit"] = w.weapon.Crit
	p := a.Parts[0]
	str := p.Value(g.Level, "minion_1%_damage_+%_per_X_player_strength")
	dex := p.Value(g.Level, "active_skill_minion_1%_attack_speed_+%_per_X_player_dexterity")
	s["ManifestStrStep"] = str
	s["ManifestDexStep"] = dex
	r.Modifiers.Add("MinionAttackSpeed", modifier.Increase, a.QualityBonus(g.Quality, "minion_attack_speed_+%"), source)
	assumption(r, source, "Копия использует местные физические показатели оружия. Особая атака заменяет обычную после перезарядки. Частота действий и положение цели оцениваются по условиям боя.")
}

type fightingPet struct {
	pack                                     *packFight
	hireling                                 *hireling
	count                                    int
	spawnGap                                 float64
	echo                                     clientmeta.WeaponEcho
	base                                     actorHit
	rate, extra, uptime, life, blind, ignite float64
	ordinary, special                        int
}

func newFightingPet(m build.Model, r *calculation.Result, g *damageGroup) *fightingPet {
	d := g.damage
	s := d.Stats
	p := &fightingPet{count: max(1, int(s["PackSize"])), spawnGap: s["PackDelay"]}
	s["MinionCount"] = float64(p.count)
	if s["ManifestWeapon"] > 0 && s["PetAttackSeconds"] == 0 {
		return p
	}
	p.prepareLife(m, r, g)
	if s["PetAttackSeconds"] <= 0 || s["PetPhysical"] <= 0 {
		return p
	}
	for _, kind := range []string{"mace", "spear", "staff", "talisman", "sword", "two_hand_sword", "dagger"} {
		if s["Echo."+kind] != 0 {
			p.echo, _ = clientmeta.Echo(kind)
			break
		}
	}
	mods := d.Mods
	p.base.chance = min(100, max(0, mods.Resolve("MinionCritChance", nil).Apply(s["PetCrit"], modifier.Exact)))
	p.base.bonus = mods.Resolve("MinionCritBonus", nil).Apply(clientmeta.Combat().MonsterCritBonus+clientmeta.Summons().CritBonus, modifier.Exact)
	v := mods.Resolve("MinionDamage", nil)
	v.Increased += mods.Resolve("MinionPhysicalDamage", nil).Increased
	if clientmeta.HasTag(g.id, "Companion") {
		v.Increased += mods.Resolve("CompanionDamage", nil).Increased
	}
	physical := v.Apply(s["PetPhysical"], modifier.Exact)
	p.base.add(d.Target, "Physical", physical)
	p.base.add(d.Target, "Chaos", physical*(g.bonus("MinionPhysicalAsChaos")+g.bonus("CompanionGainChaos"))/100)
	p.rate = mods.Resolve("MinionAttackSpeed", nil).Apply(1/s["PetAttackSeconds"], modifier.Exact)
	p.rate = min(100, max(0, p.rate))
	s["MinionAttackRate"], s["MinionAverageDamage"] = p.rate, p.base.average
	s["MinionCritChance"], s["MinionCritBonus"] = p.base.chance, p.base.bonus
	if s["HirelingLevel"] > 0 {
		p.hireling = newHireling(m, s, p.rate)
		p.prepareHirelingHit(m, g)
	}
	if s["PackSize"] > 0 {
		p.pack = newPackFight(m, g)
		s["MinionHitAfterDefence"] = p.base.parts.Total()
		s["MinionUnitDPS"] = s["MinionHitAfterDefence"] * p.rate
		s["PackSteadyHitDPS"] = s["MinionUnitDPS"] * s["PackSize"]
	}
	p.prepareEcho(m, r, g)
	return p
}
func (p *fightingPet) prepareEcho(m build.Model, r *calculation.Result, g *damageGroup) {
	v := p.echo
	if v.CooldownMS <= 0 {
		return
	}
	dist := configured(m, "enemyDistance", 3)
	if v.Stats["leap_slam_minimum_distance"] > 0 && (dist*10 < v.Stats["leap_slam_minimum_distance"] || dist*10 > v.Stats["skill_maximum_travel_distance"]) {
		return
	}
	p.extra = v.Attack / 10000
	if v.Stats["inflict_%_of_damage_as_corrupted_blood_on_hit"]+v.Stats["apply_ruptured_bleeding_as_%_of_physical_damage_dealt"] > 0 {
		warn(r, fmt.Sprintf("gem.%d.weapon", g.index), "Учтены попадания оружия. Отложенный урон от осквернённой крови кинжала или разрыва кровотечения меча требует отдельного профиля.")
	}
}

// Момент завершения атаки принадлежит текущему окну. Гибель до удара
// исключает его. Ограничение количества событий общее для всей ротации.
func (p *fightingPet) attacks(seconds float64) float64 {
	p.ordinary, p.special = 0, 0
	if p.rate <= 0 {
		return 0
	}
	if p.hireling != nil {
		return p.hireling.attack(p, seconds)
	}
	ready := 0.
	count := min(eventLimit, int(math.Floor(seconds*p.rate+timeEpsilon)))
	for i := range count {
		at := float64(i) / p.rate
		if p.extra > 0 && at+timeEpsilon >= ready {
			p.special++
			ready = at + p.echo.CooldownMS/1000
		} else {
			p.ordinary++
		}
	}
	return float64(p.ordinary) + float64(p.special)*p.extra
}
func (p *fightingPet) contribute(g *damageGroup, s map[string]float64) native.Contribution {
	seconds := s["RotationSeconds"]
	if seconds <= 0 || g.rate <= 0 {
		return native.Contribution{}
	}
	stop := min(seconds, p.uptime)
	k := fmt.Sprintf("Group%d", g.index)
	var out native.Contribution
	if p.pack != nil {
		out = p.pack.run(p, g, s, k, seconds)
	} else if h := p.hireling; h != nil && h.hit != nil {
		out = p.base.contribution(h.weight, seconds)
		h.addElements(&out, s, p.ordinary, seconds)
	} else {
		out = p.base.contribution(p.attacks(stop), seconds)
	}
	out.Ignite += p.ignite * stop / seconds
	out.Taken = g.bonus("TargetTaken")
	if g.damage.Target.Shocked {
		out.Shock = clientmeta.Ailments().ShockPct
	}
	if p.hireling != nil {
		p.hireling.report(s, k, g.damage.Stats, p.ordinary)
	}
	s[k+"CompanionSeconds"] = stop
	s[k+"CompanionCount"] = float64(p.count)
	s[k+"CompanionStrikes"] = float64(p.ordinary)
	s[k+"CompanionSpecials"] = float64(p.special)
	s[k+"CompanionHit"] = p.base.average
	s[k+"CompanionIgnite"] = out.Ignite
	return out
}

// Характеристики окончательно известны после дерева, экипировки и поддержек.
func manifestBonuses(r *calculation.Result) {
	s := r.Stats
	if n := s["ManifestStrStep"]; n > 0 {
		r.Modifiers.Add("MinionDamage", modifier.Increase, math.Floor(s["Str"]/n), "gem.manifest")
	}
	if n := s["ManifestDexStep"]; n > 0 {
		r.Modifiers.Add("MinionAttackSpeed", modifier.Increase, math.Floor(s["Dex"]/n), "gem.manifest")
	}
}

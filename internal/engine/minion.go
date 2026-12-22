package engine

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/resource"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

func configured(m build.Model, name string, fallback float64) float64 {
	if v, ok := parseNumber(m.Config[name].Value); ok && m.Config[name].Value != "" {
		return v
	}
	return fallback
}

func leveledSummon(gems []build.Gem, mods modifier.List) build.Gem {
	g := gems[0]
	if hasSummon(g) || castsSocketedSpells(g.ID) {
		g.Level = min(40, g.Level+int(mods.Resolve("MinionGemLevel", nil).Base))
	}
	for _, support := range gems[1:] {
		rule, known := clientmeta.SupportFor(support.ID)
		if !support.Enabled || !known || rule.Costs[support.Level] <= 0 || rule.Effects["minionLevel"] == 0 || !rule.Matches(g.ID) {
			continue
		}
		g.Level = min(40, g.Level+int(rule.Effects["minionLevel"]))
		break
	}
	return g
}

func addMinionBase(r *calculation.Result, g build.Gem, v clientmeta.Minion, source string) {
	r.Stats["MinionGemLevel"] = float64(g.Level)
	if v.CastMS > 0 {
		r.Stats["SummonSeconds"] = v.CastMS / 1000
		addOngoing(r, g, source)
	}
	if spectreBase(r, g, source) || undeadBase(r, g, source) || g.Quality == 0 {
		return
	}
	if summonQuality(r, g, source) {
		return
	}
	for key, value := range v.Quality {
		stat, kind := "MinionDamage", modifier.More
		if key == "empowerment" {
			stat, kind = "Empowerment", modifier.Increase
		}
		r.Modifiers.Add(stat, kind, float64(g.Quality)*value/1000, source+".quality")
		return
	}
	warnQuality(r, g, source)
}

// Значения из Umbral Souls в KeywordPopups клиента 27353744.
// Резервирование скелетов выполняется до замены, как и для обычной группы.
type soulBonus struct {
	stat, kind string
	amount     float64
}

var soulBonuses = map[string]soulBonus{
	"SkeletalWarriorWeaponSkill": {"BlockChance", modifier.Increase, 10},
	"SkeletalSniper":             {"PierceChance", modifier.Base, 25},
	"SkeletalCleric":             {"EnergyShield", modifier.Increase, 15},
	"SkeletalArsonist":           {"IgniteMagnitude", modifier.Increase, 20},
	"SkeletalStormMage":          {"ManaRegenRate", modifier.Increase, 20},
	"SkeletalFrostMage":          {"GainCold", modifier.Base, 10},
	"SkeletalBrute":              {"ImmobilisationBuildup", modifier.Increase, 25},
	"SkeletalReaver":             {"ImpaleMagnitude", modifier.Increase, 20},
}

func umbralSouls(m build.Model, r *calculation.Result) {
	if !r.Modifiers.Resolve("UmbralPerSkeleton", nil).Known {
		return
	}
	for i, g := range m.Groups {
		if !included(g, true) {
			continue
		}
		id := g.Gems[0].ID
		v, ok := soulBonuses[strings.TrimPrefix(id, "Metadata/Items/Gems/SkillGem")]
		if !ok {
			continue
		}
		if !spiritAvailable(r, i+1) {
			continue
		}
		count := summonCount(m, i+1, id)
		applySoulBonus(r, i, v, count)
	}
	if r.Stats["UmbralSouls"] > 0 {
		assumption(r, "tree.umbral", "Скелеты заменены сумрачными душами с сохранением резервирования. Число существ берётся из включённых групп.")
	}
}

func applySoulBonus(r *calculation.Result, i int, v soulBonus, count float64) {
	source := fmt.Sprintf("gem.%d.umbral", i+1)
	r.Stats["UmbralSouls"] += count
	r.Stats[fmt.Sprintf("Group%dUmbralSouls", i+1)] = count
	r.Modifiers.Add(v.stat, v.kind, count*v.amount, source)
	if v.stat == "EnergyShield" {
		shield := r.Modifiers.Resolve("EnergyShield", nil)
		extra := r.Modifiers.Resolve("ShieldFromSlots", nil).Base + r.Modifiers.Resolve("EnergyShieldFromShield", nil).Base
		addDefence(r, "EnergyShield", math.Round(shield.Apply(0, modifier.Exact)+extra*shield.MoreFactor))
	}
	if v.stat == "ImmobilisationBuildup" {
		for _, stat := range []string{"FreezeBuildup", "StunBuildup", "ElectrocutionBuildup", "PinBuildup"} {
			r.Modifiers.Add(stat, modifier.Increase, count*v.amount, source)
		}
	}
	if v.stat == "PierceChance" {
		r.Stats["SurpassingPierceChance"] += count * v.amount
	}
}

func requestedMinions(m build.Model, index int) float64 {
	if index > 0 && index <= len(m.Groups) && m.Groups[index-1].MinionCount > 0 {
		return float64(m.Groups[index-1].MinionCount)
	}
	return configured(m, "minionCount", 1)
}

func summonCount(m build.Model, index int, id string) float64 {
	n := requestedMinions(m, index)
	if maxCount := clientmeta.OngoingEffect(id).Limit; maxCount > 0 {
		n = min(n, maxCount)
	}
	return min(100, max(1, n))
}

// Резерв каждого скелета округляется самостоятельно. Копии используют
// камни одной группы, а первые бесплатные существа не оплачиваются.
func reserveSummons(m build.Model, r *calculation.Result, index int, gems []build.Gem) {
	g := leveledSummon(gems, r.Modifiers)
	count := int(summonCount(m, index, g.ID))
	rule := resource.Skill(g.ID)
	if len(resource.Reservations(g.ID)) == 0 {
		warn(r, gemSource(index, 1, g), "В снимке клиента нет шкалы резерва для этого приспешника. Укажите его резерв дополнительно.")
		return
	}
	list := slices.Clone(gems)
	list[0] = g
	reserveCount(r, index, list, max(0, count-rule.FreeMinions))
}

func minionWeight(m build.Model, d native.SkillDamage, n float64) float64 {
	s := d.Stats
	if s["ZombieLimit"] == 0 {
		return n
	}
	boosted := min(n, configured(m, "empoweredZombies", 0))
	s["EmpowermentBonus"] = d.Mods.Resolve("Empowerment", nil).Apply(s["ChargedZombieHitBonus"], modifier.Exact) / 100
	s["EmpoweredZombies"] = boosted
	return n + boosted*s["EmpowermentBonus"]
}

func (g *damageGroup) summon(m build.Model, r *calculation.Result, v clientmeta.Minion) bool {
	if g.id == clientmeta.SpectreGem && !g.spectreProfile(m, r, &v) {
		return false
	}
	d := g.damage
	s := d.Stats
	if v.CastMS > 0 && s["Duration"] <= 0 {
		warn(r, "minionLevel", "Неизвестна длительность призыва для этого уровня или варианта умения.")
		return false
	}
	summons := clientmeta.Summons()
	level := int(configured(m, "minionLevel", float64(summons.Levels[int(s["MinionGemLevel"])])))
	if g.index > 0 && g.index <= len(m.Groups) && m.Groups[g.index-1].MinionLevel > 0 {
		level = m.Groups[g.index-1].MinionLevel
	}
	if level < 1 || level > len(summons.Damage) {
		warn(r, "minionLevel", "Нет базового урона для уровня существа.")
		return false
	}
	n := summonCount(m, g.index, g.id)
	g.undeadLife(m, level)

	if g.id == clientmeta.ClericGem {
		g.minion = true
		s["MinionLevel"], s["MinionCount"] = float64(level), n
		s["MinionLifetime"] = configured(m, "minionLifetime", 0)
		return true
	}
	if g.id == clientmeta.HuskGem {
		n = min(n, s["HuskLimit"])
	}
	if v.CastMS > 0 && s["ZombieLimit"] > 0 {
		s["ZombieLimit"] += d.Mods.Resolve("TemporaryMinionLimit", nil).Base
		n = min(100, max(1, requestedMinions(m, g.index)), s["ZombieLimit"])
	}
	base := rules.Number("minion_base", summons.Damage[level-1], v.DamagePct)
	if s["ZombieLimit"] > 0 && m.Config["minionBaseHit"].Value == "" {
		base = rules.Number("summon_mean", base, 30)
		assumption(r, "minion.spread", "Для обычных атак зомби принят разброс урона ±30% с округлением границ вниз. Средний базовый урон можно задать вручную.")
	}
	base = configured(m, "minionBaseHit", base)
	bonus := d.Mods.Resolve("MinionCritBonus", nil).Apply(clientmeta.Combat().MonsterCritBonus+summons.CritBonus, modifier.Exact)
	chance := min(100, d.Mods.Resolve("MinionCritChance", nil).Apply(configured(m, "minionCritChance", minionBaseCrit(s)), modifier.Exact))
	if s["MinionBaseCritChance"] == 0 && m.Config["minionCritChance"].Value == "" {
		assumption(r, "minion.crit", "Для обычной атаки призванного существа принят базовый шанс критического удара 5%. Его можно уточнить в условиях.")
	}
	damage := d.Mods.Resolve("MinionDamage", nil)
	damage.Increased += d.Mods.Resolve("MinionPhysicalDamage", nil).Increased
	hit := max(0, damage.Apply(base, modifier.Exact)) * (1 + chance*bonus/10000)
	speed := max(0, d.Mods.Resolve("MinionAttackSpeed", nil).Apply(1000/v.AttackMS, modifier.Exact))
	gain := d.Mods.Resolve("MinionPhysicalAsChaos", nil).Base
	if clientmeta.HasTag(g.id, "CreatesCompanion") || clientmeta.HasTag(g.id, "Companion") {
		gain += d.Mods.Resolve("CompanionGainChaos", nil).Base
	}
	if gain > 0 {
		s["MinionExtraChaosHit"] = hit * gain / 100
	}
	weighted := minionWeight(m, d, n)
	if requestedMinions(m, g.index) > n {
		warn(r, "config.minionCount", "Число приспешников ограничено пределом умения.")
	}
	s["MinionWeight"] = weighted
	s["MinionCount"], s["MinionLevel"] = n, float64(level)
	s["MinionBaseHit"], s["MinionAverageDamage"], s["MinionAttackRate"] = base, hit, speed
	s["MinionCritChance"], s["MinionCritBonus"] = chance, bonus
	if s["MinionSplashRadiusMetres"] > 0 {
		s["MinionSplashHitBeforeDefence"] = (hit + s["MinionExtraChaosHit"]) * g.ordinaryDamage()
	}
	s["MinionDPSBeforeDefence"] = hit * speed * weighted * g.ordinaryDamage()
	strong := s["EmpoweredZombies"]
	s["MinionDPS"] = (g.minionHit(d.Target, 1)*(n-strong) + g.minionHit(d.Target, 1+s["EmpowermentBonus"])*strong) * speed * g.ordinaryDamage()
	g.minion = true
	if g.index == m.MainGroup {
		taken := d.Target.PhysicalTakenPct()
		if d.Target.Shocked {
			taken += clientmeta.Ailments().ShockPct
		}
		s["TotalDPS"] = s["MinionDPS"] * (1 + taken/100)
		s["SkillPartDPS"] = s["TotalDPS"]
	}
	if v.CastMS > 0 {
		s["MinionTravelSeconds"] = configured(m, "minionTravelSeconds", 0)
		s["MinionLifetime"] = min(s["Duration"], configured(m, "minionLifetime", s["Duration"]))
		g.limitMinionLife(m)
		if g.id == clientmeta.HuskGem {
			g.prepareHusk(m, r)
			return true
		}
		assumption(r, fmt.Sprintf("gem.%d.minion", g.index), "Атаки отсчитываются после призыва и подхода до гибели или окончания действия. По умолчанию цель рядом и зомби живёт весь срок. В данных клиента есть бонус критического удара, его шанс можно задать отдельно.")
		return true
	}
	s["MinionLifetime"] = configured(m, "minionLifetime", 0)
	assumption(r, fmt.Sprintf("gem.%d.minion", g.index), "Атаки постоянных приспешников учитываются до заданного времени гибели. Без него они живут до конца боя. Поиск цели и повторное воскрешение не моделируются.")
	return true
}

// Призыв может закончиться до первого удара. Усиление меняет урон,
// а число завершённых атак зависит только от времени жизни каждой копии.
func (g *damageGroup) summonedHits(start, window, weight, count, seconds float64) {
	s := g.damage.Stats
	if g.fate != nil {
		g.fate.wave(start, window, count, seconds)
	}
	active := max(0, window-s["MinionTravelSeconds"])
	rate := s["MinionAttackRate"]
	hits := math.Floor(active*rate + 1e-9)
	s["SummonedAttacks"] += count * hits
	s["SummonedAttackSeconds"] += count * active
	w := summonWindow{start + s["MinionTravelSeconds"], hits, weight, count}
	if g.minions == nil && g.presence == nil {
		g.countWave(w, seconds)
	} else {
		g.waves = append(g.waves, w)
	}
}

func (g *damageGroup) minionDamagePart() minionDamage {
	var d minionDamage
	switch {
	case g.special != nil:
		d = g.special.total
	case g.damage.Stats["SummonSeconds"] > 0:
		d = g.summoned
	case g.rate > 0 && g.minionSeconds > 0:
		d = g.basicMinionDPS(g.minionSeconds, g.aliveUntil(g.minionSeconds), 0)
	default:
		d.add(g.damage.Target, g.damage.Stats["MinionDPS"]*g.rate, 0)
	}
	return d
}
func (g *damageGroup) minionPart() native.Contribution {
	d := g.minionDamagePart()
	if extra := g.damage.Stats["MinionExtraChaosHit"]; extra > 0 {
		amount := g.damage.Stats["MinionAverageDamage"]
		if amount > 0 {
			v := d.hits * extra / amount * (1 - g.damage.Target.Resist["Chaos"]/100)
			d.hits += v
			d.chaos += v
		}
	}
	p := native.Contribution{Hits: d.hits, BreakBonus: d.bonus, Taken: g.damage.Mods.Resolve("TargetTaken", nil).Base}
	p.Parts.Add("Physical", d.hits-d.chaos-d.fire-d.cold)
	p.Parts.Add("Cold", d.cold)
	p.Parts.Add("Fire", d.fire)
	p.Parts.Add("Chaos", d.chaos)
	if chance := g.damage.Mods.Resolve("MinionWither", nil).Base; chance > 0 {
		p.AddedWither = 4 * g.minionHitRate() * min(1, chance/100)
	}
	return p
}

func (g *damageGroup) minionHitRate() float64 {
	s := g.damage.Stats
	rate := s["MinionAttackRate"] * s["MinionCount"] * g.rate
	if g.minionSeconds <= 0 {
		return rate
	}
	if s["SummonSeconds"] > 0 {
		return s["SummonedAttacks"] / g.minionSeconds
	}
	end := g.aliveUntil(g.minionSeconds)
	return rate * (end + g.lastGaspBonus(0, end)) * g.ordinaryDamage() / g.minionSeconds
}

type summonSlot struct {
	group      *damageGroup
	boosted    bool
	companions []*summonSlot
	ready      float64
}

// У каждой копии собственный срок жизни. За заряд до двух обычных
// зомби появляются вместе с усиленным. Без заряда их призывают отдельно.
func summonSlots(groups []*damageGroup) []*summonSlot {
	var slots []*summonSlot
	for _, g := range groups {
		s := g.damage.Stats
		n, strong := int(s["MinionCount"]), int(s["EmpoweredZombies"])
		group := make([]*summonSlot, n)
		for i := range group {
			group[i] = &summonSlot{group: g, boosted: i < strong}
		}
		for i := 0; i < strong; i++ {
			first := min(n, strong+i*2)
			group[i].companions = group[first:min(first+2, n)]
		}
		slots = append(slots, group...)
	}
	return slots
}

func (g *damageGroup) aliveUntil(seconds float64) float64 {
	if life := g.damage.Stats["MinionLifetime"]; life > 0 {
		return min(seconds, life)
	}
	return seconds
}

func minionBaseCrit(s map[string]float64) float64 {
	if v, ok := s["MinionBaseCritChance"]; ok {
		return v
	}
	return 5
}

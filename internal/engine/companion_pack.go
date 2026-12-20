package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
	"math"
)

const beastGem = "Metadata/Items/Gems/SkillGemSummonBeast"
const packLife = "active_skill_minion_life_+%_final"

// У каждого пойманного зверя свой резерв. К базовому значению применяются
// те же поддержка, качество и округление, что и у постоянных приспешников.
func reserveBeast(m build.Model, r *calculation.Result, index int, gems []build.Gem) {
	cost := configured(m, "beastSpiritCost", 0)
	if cost <= 0 {
		missing(r, gemSource(index, 1, gems[0]), "Укажите базовый резерв духа пойманного зверя. Без него зверь не участвует в ротации.")
		return
	}
	reserveWithBase(r, index, gems, 1, cost)
}

func beastAttack(m build.Model, r *calculation.Result, source string) {
	s := r.Stats
	s["CompanionGroup"] = 1
	s["PetPhysical"] = configured(m, "minionBaseHit", 0)
	s["PetAttackSeconds"] = configured(m, "beastAttackSeconds", 0)
	s["PetCrit"] = configured(m, "minionCritChance", 5)
	if s["PetPhysical"] <= 0 || s["PetAttackSeconds"] <= 0 {
		missing(r, source, "Для приручённого зверя укажите базовый физический урон и время его обычной атаки.")
	}
	assumption(r, source, "Профиль приручённого зверя задают условия боя. Учитывается обычная атака, особые действия конкретного монстра не заданы.")
}

func prepareBeast(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, source string) {
	beastAttack(m, r, source)
	if configured(m, "beastSpiritCost", 0) <= 0 {
		r.Stats["PetAttackSeconds"] = 0
	}
	for _, stat := range []string{"active_skill_minion_damage_+%_final", "active_skill_hidden_minion_damage_+%_final"} {
		r.Modifiers.Add("MinionDamage", modifier.More, a.Parts[0].Value(g.Level, stat), source)
	}
}

type packProfile struct {
	size             string
	damage, attackMS float64
}

// MonsterVarieties 27491293, строки 1771, 1776 и 3141. Коэффициент базового
// урона и интервал относятся к одному существу, резерв — ко всей стае.
var packProfiles = map[string]packProfile{
	"WolfPackPlayer":     {"skill_wolf_pack_size", 70, 800},
	"HyenaCacklePlayer":  {"skill_hyena_cackle_size", 77, 1000},
	"WerewolfPackPlayer": {"skill_werewolf_pack_size", 105, 1170},
}

func packLevel(m build.Model, gemLevel int) int {
	level := int(configured(m, "minionLevel", float64(clientmeta.Summons().Levels[gemLevel])))
	if m.MainGroup > 0 && m.MainGroup <= len(m.Groups) && m.Groups[m.MainGroup-1].MinionLevel > 0 {
		return m.Groups[m.MainGroup-1].MinionLevel
	}
	return level
}

func preparePack(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, source string) bool {
	profile, ok := packProfiles[a.ID]
	if !ok {
		return false
	}
	s := r.Stats
	s["CompanionGroup"] = 1
	level := packLevel(m, g.Level)
	table := clientmeta.Summons().Damage
	part := a.Parts[0]
	n := math.Floor(part.Value(g.Level, profile.size) + a.QualityBonus(g.Quality, profile.size))
	if level < 1 || level > len(table) || n < 1 || n > 100 {
		missing(r, source, "Для этого уровня нет размера стаи или базового урона её участников.")
		return true
	}
	s["PackSize"] = n
	s["PackDelay"] = part.Value(g.Level, "skill_minion_summon_delay_interval_ms") / 1000
	s["PetPhysical"] = configured(m, "minionBaseHit", rules.Number("minion_base", table[level-1], profile.damage))
	s["PetAttackSeconds"] = profile.attackMS / 1000
	s["PetCrit"] = configured(m, "minionCritChance", 5)
	s["MinionLevel"] = float64(level)
	r.Modifiers.Add("MinionLife", modifier.More, part.Value(g.Level, packLife)+a.QualityBonus(g.Quality, packLife), source)
	assumption(r, source, "Стая появляется по одному существу с интервалом из данных умения. Время жизни ограничивает общее окно атак.")
	switch a.ID {
	case "HyenaCacklePlayer":
		warn(r, source, "Учтены атаки и здоровье гиен. Сковывание при появлении и увечье при попадании не рассчитаны.")
	case "WerewolfPackPlayer":
		warn(r, source, "Учтены атаки волколаков. Взрыв при гибели и усиление от лунного благословения не рассчитаны.")
	}
	return true
}

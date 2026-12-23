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

const (
	wolfPack     = "WolfPackPlayer"
	hyenaPack    = "HyenaCacklePlayer"
	werewolfPack = "WerewolfPackPlayer"
)

var packSize = map[string]string{
	wolfPack: "skill_wolf_pack_size", hyenaPack: "skill_hyena_cackle_size", werewolfPack: "skill_werewolf_pack_size",
}

// MonsterTypes 27615557, строки 256, 258, 259 и 1765. Разброс 20%.
// Округление границ диапазона предшествует усреднению и криту.
func packBase(ally, pct float64) float64 {
	v := rules.Number("minion_base", ally, pct)
	return (math.Floor(v*.8) + math.Floor(v*1.2)) / 2
}

func packQuality(id, key string) bool {
	if id == azmeriWolf {
		return key == packLife
	}
	size, ok := packSize[id]
	return ok && (key == size || key == packLife)
}

func packLevel(m build.Model, gemLevel int) int {
	level := int(configured(m, "minionLevel", float64(clientmeta.Summons().Levels[gemLevel])))
	if m.MainGroup > 0 && m.MainGroup <= len(m.Groups) && m.Groups[m.MainGroup-1].MinionLevel > 0 {
		return m.Groups[m.MainGroup-1].MinionLevel
	}
	return level
}

func preparePack(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, source string) bool {
	profile, ok := clientmeta.Pack(a.ID)
	if !ok {
		return false
	}
	s := r.Stats
	s["CompanionGroup"] = 1
	level := packLevel(m, g.Level)
	table := clientmeta.Summons().Damage
	part := a.Parts[0]
	key := packSize[a.ID]
	n := math.Floor(part.Value(g.Level, key) + a.QualityBonus(g.Quality, key))
	if level < 1 || level > len(table) || n < 1 || n > 100 {
		missing(r, source, "Для этого уровня нет размера стаи или базового урона её участников.")
		return true
	}
	s["PackSize"] = n
	s["PackDelay"] = part.Value(g.Level, "skill_minion_summon_delay_interval_ms") / 1000
	s["PetPhysical"] = configured(m, "minionBaseHit", packBase(table[level-1], profile.DamagePct))
	s["PetAttackSeconds"] = profile.AttackMS / 1000
	s["PetCrit"] = configured(m, "minionCritChance", profile.CritPct)
	s["MinionLevel"] = float64(level)
	r.Modifiers.Add("MinionLife", modifier.More, part.Value(g.Level, packLife)+a.QualityBonus(g.Quality, packLife), source)
	assumption(r, source, "Существа появляются по очереди и атакуют одну цель. Время жизни отсчитывается отдельно от появления каждого существа.")
	switch a.ID {
	case hyenaPack:
		assumption(r, source, "Близкая цель слышит крик при появлении каждой гиены. Для увечья рассчитано ожидаемое время действия при независимых попаданиях.")
	case werewolfPack:
		assumption(r, source, "Взрыв учитывается при гибели рядом с целью. Обычная атака волколака выбрана без особых действий босса.")
	}
	return true
}

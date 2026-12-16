package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func augmentPassives(m build.Model, r *calculation.Result) {
	mods := &r.Modifiers
	if !mods.Resolve("PenaltyPerAugment", nil).Known {
		return
	}
	idols := configured(m, "idolCount", 0)
	addPer(mods, "CompanionPerIdol", "CompanionDamage", idols)
	addPer(mods, "EfficiencyPerIdol", "SpiritEfficiency", idols)
	count := mods.Resolve("EquippedRunes", nil).Base + configured(m, "otherAugments", 0)
	for _, element := range []string{"Fire", "Cold", "Lightning"} {
		mods.Add(element+"Resist", modifier.Base, count*mods.Resolve("PenaltyPerAugment", nil).Base, "tree.augments")
	}
	r.Stats["NonIdolAugments"] = count
	r.Stats["EquippedIdols"] = idols
	assumption(r, "tree.augments", "Руны взяты из экипировки. Количество идолов и прочих вставок задаётся отдельно.")
}

func passiveInventory(m build.Model, r *calculation.Result) {
	s := r.Stats
	prosperoCoins(m, r)
	for _, slot := range []string{"Helmet", "Body", "Gloves", "Boots"} {
		if n := s[slot+"RuneSockets"]; n > 0 {
			s["TattooRuneSockets"] += n
		}
	}
	if s["TattooRuneSockets"] > 0 {
		diagnostic(r, "info", "tree.tattoos", "Показаны дополнительные гнёзда по частям тела. Эффекты рун в этих гнёздах требуют данных о вставках.")
	}
	if s["GloryPerKill"] > 0 || s["GloryPerSecond"] > 0 {
		seconds := configured(m, "rotationSeconds", 10)
		kills := math.Floor(seconds*configured(m, "trapKillsPerSecond", 0) + 1e-9)
		raw := kills*s["GloryPerKill"] + math.Floor(seconds*s["GloryPerSecond"])
		s["GloryGenerated"] = math.Floor(raw * (1 + s["GloryGenerationPct"]/100))
	}
}

func prosperoCoins(m build.Model, r *calculation.Result) {
	s := r.Stats
	if limit := s["ProsperoCoinLimit"]; limit > 0 {
		count := configured(m, "prosperoCoins", 0)
		s["ProsperoCoinsFree"] = max(0, limit-count)
		s["ProsperoCoinDrops"] = configured(m, "uniqueBossKills", 0)
		if count > limit {
			diagnostic(r, "invalid", "prosperoCoins", "Одновременно можно надеть не более двух монет Просперо.")
		}
		if count > 0 {
			warn(r, "prosperoCoins", "Свойства конкретных монет Просперо не заданы.")
		}
	}
}

func beastPossession(m build.Model, r *calculation.Result) {
	const skill = "Metadata/Items/Gem/SkillGemTameBeast"
	step := r.Modifiers.Resolve("BeastSpiritInterval", nil).Base
	if step <= 0 {
		return
	}
	s := r.Stats
	s["BeastSpiritInterval"] = step
	switch m.Config["uniqueTamedBeast"].Value {
	case "false":
		return
	case "":
		if grantedGroup(m, skill) > 0 {
			missing(r, "uniqueTamedBeast", "Укажите, призван ли уникальный зверь, чтобы рассчитать смену духов.")
		}
		return
	}
	seconds := configured(m, "rotationSeconds", 10)
	// При смене ровно на границе боя следующий дух не успевает подействовать.
	s["BeastSpiritWindows"] = math.Ceil(seconds / step)
	s["BeastSpiritChanges"] = max(0, s["BeastSpiritWindows"]-1)
	s["BeastSpiritLastSeconds"] = seconds - step*s["BeastSpiritChanges"]
	s["UniqueBeastMovementFactor"] = r.Modifiers.Resolve("UniqueBeastMovement", nil).Apply(1, modifier.Exact)
	warn(r, "tree.39887.spirit", "Учтены скорость зверя и смена духов каждые 20 секунд. Случайные свойства конкретных азмерийских духов не входят в урон и защиту.")
}

func conditionalEvents(m build.Model, r *calculation.Result) {
	s := r.Stats
	base := func(key string) float64 { return r.Modifiers.Resolve(key, nil).Base }
	if s["PhasedDelay"] > 0 {
		assumption(r, "defence.phased", "Снижение урона действует сразу. Через 4 секунды отдельно списывается 30% исходного урона без повторного попадания. Запас на один удар не включает отложенную потерю.")
	}
	if base("PoisonLock") > 0 {
		assumption(r, "tree.poison", "Отравления оценены для равномерных попыток в длительном бою. Обычный яд не обновляется, некротический учитывается после истечения обычного.")
	}
	if s["ApparitionOnCast"] > 0 {
		assumption(r, "tree.apparition", "Двойник расходует один заряд энергии на подходящие чары. Его попадание рассчитано с базовыми свойствами тех же чар без отдельного времени сотворения.")
	}
	if s["SpectralImpalePct"] > 0 {
		assumption(r, "tree.spectral", "Для извлечения призрачных проколов взрыв и нейротоксин рассчитаны на одной цели. Уязвимость к хаосу учтена в последующих связанных попаданиях.")
		if s["EnemyAilmentThreshold"] == 0 && m.Config["enemyAilmentThreshold"].Value == "" && s["TrapThrow"] > 0 {
			missing(r, "enemyAilmentThreshold", "Для накопления нейротоксина задайте порог состояний.")
		}
	}
	if base("BondedModifiers") > 0 && configured(m, "idolCount", 0) > 0 {
		warn(r, "tree.idols", "Для связанных свойств идолов требуются их идентификаторы. Количества идолов недостаточно.")
	}
	beastPossession(m, r)
	passiveInventory(m, r)
	movementEvents(m, r)
	triggeredPassives(m, r)
}

func movementEvents(m build.Model, r *calculation.Result) {
	s := r.Stats
	base := func(key string) float64 { return r.Modifiers.Resolve(key, nil).Base }
	if step := base("FeatherInterval"); step > 0 {
		step /= r.Modifiers.Resolve("FeatherSpeed", nil).Apply(1, modifier.Exact)
		count := min(base("FeatherLimit"), math.Floor(configured(m, "secondsBeforeRoll", 0)/step))
		s["FeathersBeforeRoll"] = count
		if count > 0 && m.Config["rolledRecently"].Value == "true" {
			s["PrimalBountyTriggers"] = 1
			used := min(count, max(1, base("FeatherRollLimit")))
			count -= used
			s["PrimalBountyMorePct"] = (used - 1) * base("BountyMorePerFeather")
		}
		s["FeathersRemaining"] = count
	}
	if step := base("WispDistance"); step > 0 {
		s["WispsOnNextAttack"] = min(base("WispLimit"), math.Floor(configured(m, "movedMetres", 0)/step))
	}
	valourGains(m, r)
}

func valourGains(m build.Model, r *calculation.Result) {
	s := r.Stats
	base := func(key string) float64 { return r.Modifiers.Resolve(key, nil).Base }
	if step := base("ValourInterval"); step > 0 {
		v := math.Floor(configured(m, "spentGlory", 0)/10) * base("ValourPerTenGlory")
		if m.Config["enemyRare"].Value == "true" || m.Config["enemyUnique"].Value == "true" {
			if configured(m, "presenceDistance", configured(m, "enemyDistance", 0)) <= clientmeta.Hazards().Presence {
				v += math.Floor(configured(m, "rotationSeconds", 10)/step) * base("ValourAmount")
			}
		}
		s["ValourGained"] = v
		s["HonourboundAttacksAvailable"] = math.Floor(v / 5)
	}
}

func triggeredPassives(m build.Model, r *calculation.Result) {
	s := r.Stats
	base := func(key string) float64 { return r.Modifiers.Resolve(key, nil).Base }
	if base("SpiritPerTotem") > 0 {
		s["AncestralSpiritsTriggered"] = configured(m, "summonedTotems", 0) * base("SpiritPerTotem")
	}
	if base("RevealWeakness") > 0 && (m.Config["enemyRare"].Value == "true" || m.Config["enemyUnique"].Value == "true") {
		s["WeaknessRevealed"] = 1
	}
	if base("ExtraFreezePerPower") > 0 {
		s["ExtraFreezeUseChance"] = base("ExtraFreezePerPower") * configured(m, "enemyPower", 0)
	}
	if pct := s["TimeLostRadiusPct"]; pct > 0 {
		s["TimeLostRadius"] = configured(m, "timeLostRadius", 0) * (1 + pct/100)
	}
	if base("EmpoweredImpale") > 0 && m.Config["empoweredAttack"].Value == "true" {
		s["EmpoweredImpaleChance"] = 100
	}
	if base("AmbushCorruptedBlood") > 0 {
		s["AmbushCorruptedBloodPct"] = base("AmbushCorruptedBlood")
	}
	explainTriggeredPassives(r)
}

func explainTriggeredPassives(r *calculation.Result) {
	base := func(key string) float64 { return r.Modifiers.Resolve(key, nil).Base }
	for _, key := range []string{"FeatherInterval", "WispDistance", "ValourInterval", "SpiritPerTotem", "AmbushCorruptedBlood"} {
		if base(key) > 0 {
			assumption(r, "tree.trigger", "Вычислены условия срабатывания и доступные применения. Урон отдельного действия без модели попадания не прибавлен к ротации.")
			break
		}
	}
}

func extraRepeatChance(g *damageGroup) float64 {
	if clientmeta.HasTag(g.id, "Multicastable") {
		return g.bonus("SpellRepeatChance")
	}
	if clientmeta.HasTag(g.id, "Barrageable") {
		return g.bonus("AttackRepeatChance")
	}
	return 0
}

type spellSacrifice struct {
	current, max, cost, recharge, start, bonus, spent, casts float64
}

func newSacrifice(m build.Model, r *calculation.Result) spellSacrifice {
	s := r.Stats
	if s["SpellSacrificePct"] == 0 && s["MysticismMorePct"] == 0 || s["EnergyShield"] <= 0 {
		return spellSacrifice{}
	}
	es := s["EnergyShield"]
	v := spellSacrifice{current: min(es, configured(m, "initialShield", es)), max: es,
		cost: math.Ceil(es * s["SpellSacrificePct"] / 100), recharge: s["EnergyShieldRechargePerSecond"],
		bonus: r.Modifiers.Resolve("SpellSacrificeDamage", nil).Apply(1, modifier.Exact)}
	if m.Config["hitRecently"].Value == "true" {
		v.start = s["EnergyShieldRechargeDelay"]
	}
	if v.cost == 0 {
		return v
	}
	assumption(r, "tree.sacrifice", "Жертва щита рассчитана при самостоятельном сотворении чар. Неполная жертва не усиливает урон. Входящие попадания рассчитываются отдельно.")
	return v
}

func (v *spellSacrifice) advance(from, to float64) {
	if v.max > 0 {
		v.current = min(v.max, v.current+max(0, to-max(from, v.start))*v.recharge)
	}
}

func (v *spellSacrifice) cast(g *damageGroup, now float64) float64 {
	if v.cost == 0 || g.automatic || !clientmeta.HasTag(g.id, "Spell") {
		return 1
	}
	amount := min(v.current, v.cost)
	v.current -= amount
	v.spent += amount
	if g.bonus("SacrificeKeepsRecharge") == 0 {
		v.start = now + g.damage.Stats["EnergyShieldRechargeDelay"]
	}
	if amount < v.cost {
		return 1
	}
	v.casts++
	return v.bonus
}

func (v spellSacrifice) report(s map[string]float64) {
	if v.cost > 0 {
		s["ShieldSacrificeCost"] = v.cost
		s["ShieldSacrificed"] = v.spent
		s["SacrificeBoostedCasts"] = v.casts
		s["ShieldAfterCasting"] = v.current
	}
}

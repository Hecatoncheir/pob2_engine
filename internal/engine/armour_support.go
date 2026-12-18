package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Разрушение от завершающего удара относится только к его контактам.
// Повторные удары теней и последующие атаки не наследуют признак.
type breakSupport struct {
	disk, maimUsed                                                                bool
	diskLoss, maimPct                                                             float64
	final, charged                                                                bool
	mult, finalFlat, frenzy, poison, crush, crushMS, frozen, immobilise, smelting float64
	cold, lightning                                                               bool
}

type armourDebuffs struct {
	sandLoss, maimLoss                                                       float64
	smeltingSeconds                                                          float64
	effects                                                                  native.ArmourEffects
	crushUntil, crushPct, frozenPct                                          float64
	finalLoss, poisonLoss, frenzyLoss, immobiliseLoss, crushLoss, frozenLoss float64
}

func (g *damageGroup) prepareBreakSupport(mult float64) bool {
	b := &g.armour
	b.mult = mult
	b.diskLoss = g.bonus("DiskBreak") * mult
	b.maimPct = g.bonus("MaimBreak") / 100
	b.finalFlat = g.bonus("FinalStrikeBreak") * mult
	b.frenzy = g.bonus("FrenzyBreak") * mult / 100
	b.poison = g.bonus("PoisonBreak") * mult / 100
	b.crush = g.bonus("CrushBreak") / 100
	b.crushMS = g.bonus("CrushMS")
	b.frozen = g.bonus("FrozenBreak") / 100
	b.immobilise = g.bonus("ImmobiliseBreak") / 100
	b.smelting = g.bonus("SmeltingOnBreak")
	b.cold = g.bonus("BreakCold") > 0
	b.lightning = g.bonus("BreakLightning") > 0
	return g.damage.Stats["BreakFromIgnitePct"]+b.diskLoss+b.maimPct+b.finalFlat+b.frenzy+b.poison+b.crushMS+b.frozen+b.immobilise > 0
}

func (f *fight) finalStrike(g *damageGroup, factor float64) {
	g.armour.final = true
	f.strikeOnce(g, factor)
	g.armour.final = false
}

func (f *fight) spendForBreak(g *damageGroup) {
	b := &g.armour
	if b.frenzy > 0 {
		b.charged = f.charges.consume(g, frenzy, 1) > 0
	}
}

// Доля урона яда берётся за полную длительность одного наложения.
// Счётчик успешных попаданий уже учитывает меткость.
func poisonAmount(d native.SkillDamage) float64 {
	h := d.PoisonHit()
	chance := d.ExpectedHits() / max(1, d.Target.HitsPerUse)
	if chance <= 0 {
		return 0
	}
	return h.DPS * h.Seconds * min(1, h.Chance/chance)
}

// Эффекты на цели действуют и на удары других групп. Проверяем их до
// наложения новых эффектов, чтобы первое попадание не усиливало само себя.
func (f *fight) supportBreak(b *armourStrike, d native.SkillDamage, n, physical float64) float64 {
	a := f.armour
	var amount float64
	add := func(sum *float64, value float64) {
		*sum += n * value
		amount += value
	}
	if b.disk {
		add(&a.sandLoss, b.diskLoss)
	}
	if b.maimPct > 0 && !b.maimUsed {
		loss := a.base * b.maimPct
		a.maimLoss += loss
		amount += loss / n
		b.maimUsed = true
	}
	if b.final {
		add(&a.finalLoss, b.finalFlat)
	}
	if b.charged {
		add(&a.frenzyLoss, b.frenzy*physical)
	}
	if b.poison > 0 {
		add(&a.poisonLoss, b.poison*poisonAmount(d))
	}
	if f.now < a.crushUntil {
		add(&a.crushLoss, b.mult*a.crushPct*physical)
	}
	if f.now < f.frost.until {
		add(&a.frozenLoss, b.mult*a.frozenPct*physical)
	}
	if b.crushMS > 0 {
		a.crushUntil = f.now + b.crushMS/1000
		a.crushPct = b.crush
		a.effects.Crushed = true
	}
	return amount
}

func (f *fight) immobiliseBreak(g *damageGroup, freeze bool) {
	f.createWardDrop(false)
	f.explodeDarkness(false)
	a, b := f.armour, &g.armour
	if a == nil {
		return
	}
	if freeze {
		a.frozenPct = b.frozen
	}
	if b.immobilise <= 0 {
		return
	}
	a.advance(f.now)
	if a.sundered {
		return
	}
	amount := a.base * b.immobilise
	a.immobiliseLoss += amount
	f.applyBreak(g, amount)
	a.record(f.now)
}

// Новый источник определяет, на какие стихии переносится разрушение.
// Обновление длительности не даёт ещё один заряд или прибавку плавки.
func (f *fight) applyBreak(g *damageGroup, amount float64) {
	a, b := f.armour, &g.armour
	if f.bolts.riven > 0 && a.broken {
		return
	}
	if !a.apply(f.now, amount, b.duration) {
		return
	}
	f.scavengePlating()
	a.effects.Cold = b.cold
	a.effects.Lightning = b.lightning
	a.effects.SmeltingPct = min(20, a.effects.SmeltingPct+b.smelting)
	f.breakDaze(g)
	f.childArmour(g, onArmourBroken)
	f.charges.grant(f.now, g, endurance, b.earned.take(f.charges.enemyPower*b.charge))
}

func (a *armourEvents) reportBreakSupport(s map[string]float64) {
	if a.sandLoss > 0 {
		s["SandArmourBreak"] = a.sandLoss
	}
	if a.maimLoss > 0 {
		s["MaimArmourBreak"] = a.maimLoss
	}
	for key, v := range map[string]float64{
		"FinalStrikeArmourBreak":   a.finalLoss,
		"PoisonArmourBreak":        a.poisonLoss,
		"FrenzyArmourBreak":        a.frenzyLoss,
		"CrushedArmourBreak":       a.crushLoss,
		"FrozenArmourBreak":        a.frozenLoss,
		"ImmobiliseArmourBreak":    a.immobiliseLoss,
		"SmeltingPhysicalTakenPct": a.effects.SmeltingPct,
	} {
		if v > 0 {
			s[key] = v
		}
	}
}

func (p *rotationPlan) breakAssumptions(r *calculation.Result) {
	for _, g := range p.groups {
		b := &g.armour
		if b.smelting > 0 {
			assumption(r, "target.smelting", "Плавка добавляет получаемый физический урон после каждого полного разрушения. Для ударов учитывается момент применения, для периодического урона используется средний бонус за бой.")
		}
		if b.poison > 0 {
			assumption(r, "target.corrosion", "Разрушение от коррозии учитывает ожидаемый урон одного наложения за весь срок яда при успешном попадании.")
		}
		if b.immobilise > 0 {
			assumption(r, "target.rift", "При заморозке или электризации доля разрушения отсчитывается от исходной брони цели.")
		}
	}
}

func (g *damageGroup) dotTaken(s map[string]float64, dot float64) float64 {
	if g.damage.DotType == "Physical" {
		return dot + s["SmeltingMeanTakenPct"]/100
	}
	return dot
}

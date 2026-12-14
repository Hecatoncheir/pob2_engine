package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Выбор профиля включает оценку. Без профиля её можно
// включить отдельно. Явное значение рейтинга, включая ноль, важнее таблицы.
func prepareArmour(m *build.Model, r *calculation.Result) {
	s := r.Stats
	profile := opponentKind(m.Config["enemyProfile"].Value)
	enabled := profile != "" && profile != "default" || usesArmourBreak(*m)
	if flag := m.Config["useEnemyArmour"].Value; flag != "" {
		enabled = flag == "true"
	}
	lost := configured(*m, "enemyArmourBreak", 0)
	broken := m.Config["enemyBrokenArmour"].Value == "true"
	if !enabled && !broken && lost == 0 && m.Config["enemyArmour"].Value == "" {
		return
	}
	base := configured(*m, "enemyArmour", s["EnemyBaseArmour"])
	if base < 0 || base > 1e9 || lost < 0 || lost > 1e9 {
		return
	}
	if broken || (base > 0 && lost >= base) {
		broken = true
		lost = base
	}
	if m.Config["enemyBrokenArmour"].Value == "" || broken {
		setFlag(m, "enemyBrokenArmour", broken)
	}
	s["EnemyArmour"] = max(0, base-lost)
	s["EnemyArmourLost"] = min(lost, base)
}

func targetArmour(m build.Model, r *calculation.Result, t *native.Target) bool {
	s := r.Stats
	t.ArmourBreakFire = r.Modifiers.Resolve("ArmourBreakFire", nil).Known
	t.ArmourBreakAll = r.Modifiers.Resolve("ArmourBreakAll", nil).Known
	t.ArmourBreakEffectPct = r.Modifiers.Resolve("ArmourBreakEffect", nil).Increased
	t.BrokenArmour = m.Config["enemyBrokenArmour"].Value == "true"
	t.SunderedArmour = m.Config["enemySunderedArmour"].Value == "true"
	if t.SunderedArmour && !t.BrokenArmour {
		missing(r, "enemySunderedArmour", "Для эффекта «Расколотая броня» нужна полностью разрушенная броня цели.")
		return false
	}
	if m.Config["enemyArmourBreakRemaining"].Value != "" && !t.BrokenArmour && s["EnemyArmourLost"] == 0 {
		missing(r, "enemyArmourBreakRemaining", "Задайте начальное разрушение брони или очистите оставшееся время эффекта.")
		return false
	}
	if t.BrokenArmour {
		s["EnemyPhysicalHitTakenPct"] = t.PhysicalTakenPct()
		assumption(r, "target.broken", "В начале боя броня цели полностью разрушена. Прибавка к получаемому урону от попаданий не усиливает постепенный урон.")
	}
	if m.Config["enemyPhysicalReduction"].Value != "" {
		t.Resist["Physical"] = configured(m, "enemyPhysicalReduction", 0)
		s["EnemyPhysicalReduction"] = t.Resist["Physical"]
		diagnostic(r, "info", "target.reduction", "Заданный процент снижения физического урона заменяет расчёт по броне цели.")
		return true
	}
	t.Armour = s["EnemyArmour"]
	if t.Armour > 0 {
		assumption(r, "target.armour", "Снижение физического урона оценено по броне цели и урону каждого попадания. Обычные и критические удары рассчитаны отдельно. Базовое значение по уровню не учитывает индивидуальные свойства монстра.")
	}
	return true
}

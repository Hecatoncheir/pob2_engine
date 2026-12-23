package engine

// Поддержка даёт свойство за добивание этим умением, но сама по себе
// не даёт добивающего удара. Случайное свойство не выбираем за игрока.
func amanamuTithe(a supportAction, chance float64) {
	flat("AmanamuChance")(a, chance)
	a.r.Stats["AmanamuChancePct"] = chance
	assumption(a.r, a.source, "Учтены получение и время действия свойства Бездны при добивании. Случайный бонус конкретного монстра неизвестен и в урон не включён.")
}

func (f *fight) abyssalReward(g *damageGroup) {
	chance := min(1, g.bonus("AmanamuChance")/100)
	if chance <= 0 {
		return
	}
	f.gems.add("AmanamuModifiers", chance)
	f.gems.add("AmanamuActiveSeconds", min(20, max(0, f.seconds-f.now))*chance)
}

// Три взаимоисключающих исхода одной встречи с целью. Дополнительные
// противники не повышают урон по первой цели.
func gambleshot(a supportAction, _ float64) {
	mode := int(a.input("gambleshotResult"))
	if mode == 0 {
		assumption(a.r, a.source, "Для Выстрела наудачу принято равновероятное распределение трёх исходов. Для конкретного исхода укажите его в условиях боя.")
	}
	for i, key := range []string{"GambleFork", "GambleChain", "GamblePierce"} {
		chance := 1. / 3
		if mode != 0 {
			chance = 0
			if mode == i+1 {
				chance = 1
			}
		}
		a.r.Stats[key+"Pct"] = chance * 100
	}
	a.r.Stats["GambleNearby"] = max(0, a.input("nearbyEnemies"))
	assumption(a.r, a.source+".targets", "Для развилки доступны до двух соседей, для перехода по цепи или пронзания — один. Оценка относится к первому контакту с целью и предполагает подходящее расположение соседей.")
}

func (f *fight) gambleshot(g *damageGroup) {
	s := g.damage.Stats
	n, ok := s["GambleNearby"]
	if !ok {
		return
	}
	hits := g.damage.ExpectedHits() / 100
	forks := hits * s["GambleForkPct"]
	chains := hits * s["GambleChainPct"]
	pierces := hits * s["GamblePiercePct"]
	f.gems.add("GambleForks", forks)
	f.gems.add("GambleChains", chains)
	f.gems.add("GamblePierces", pierces)
	f.gems.add("GambleSecondaryTargets", forks*min(2, n)+(chains+pierces)*min(1, n))
}

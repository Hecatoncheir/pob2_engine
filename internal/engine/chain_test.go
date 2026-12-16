package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func chainTotem(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w, m := maceBuild(t)
	const id = "Metadata/Items/Gems/SkillGemShockwaveTotem"
	w.Gems = append(w.Gems, gem{ID: id})
	m.Groups[0].Gems[0] = build.Gem{ID: id, Level: 10, Enabled: true}
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "10"}, "hitChance": {Value: "100"}}
	return w, m
}

func TestChainTotem(t *testing.T) {
	w, m := chainTotem(t)
	r := modelResult(t, w, m)
	// После установки за 0,6 с первый удар требует ещё 0,69 / 0,5 с.
	checkValues(t, r, map[string]float64{"Group1FirstHitSeconds": 1.98, "TotemAttackSeconds": 1.38, "Group1Uses": 1, "Group1Strikes": 6, "RotationManaSpent": 13})
	m.Config["onJaggedGround"] = build.ConfigValue{Value: "true"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1ShockwaveTotemQuakePlayerStrikes": 6, "Group1ShockwaveTotemJaggedQuakePlayerStrikes": 1, "Group1Strikes": 7, "RotationManaSpent": 13})
	assertDamageBins(t, r.CombatLog)
}

func TestChainTotemEnd(t *testing.T) {
	w, m := chainTotem(t)
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "1"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1Uses": 1, "RotationManaSpent": 13})
	if r.Stats["Group1Strikes"] != 0 || r.Stats["FullDPS"] != 0 {
		t.Fatal("Удар тотема за пределами ротации")
	}
}

func TestChainStakes(t *testing.T) {
	w, m := salvo(t, "GravenStakes")
	m.Config["enemyPower"] = build.ConfigValue{Value: "2"}
	m.Config["initialStakes"] = build.ConfigValue{Value: "5"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"Group1BoltReloads": 0, "Group1Uses": 5, "Group1FirstHitSeconds": 0.625, "ImpalesApplied": 10,
		"Group1GravenStakesPlayerStrikes": 5, "Group1GravenStakesExplosionPlayerStrikes": 5,
	})
	assertDamageBins(t, r.CombatLog)
	m.Config["initialStakes"] = build.ConfigValue{Value: "0"}
	r = modelResult(t, w, m)
	if r.Stats["Group1Uses"] != 0 || r.Stats["Group1Strikes"] != 0 {
		t.Fatal("Колья не допускают ручную перезарядку")
	}
}

func TestChainWard(t *testing.T) {
	f := fight{chainState: sequenceState{ward: 40, capacity: 40, regen: 2}}
	if !f.spendSequenceWard(28) || !f.spendSequenceWard(12) || f.spendSequenceWard(12) {
		t.Fatal("Неверное списание защиты")
	}
	f.now = 6
	if !f.spendSequenceWard(12) || f.chainState.ward != 0 || f.chainState.spent != 52 || f.chainState.short != 1 {
		t.Fatal(f.chainState.spent)
	}
	f.defence = &sharedDefence{series: defenceSeries{ward: 15}}
	f.now = 12
	if !f.spendSequenceWard(12) || f.defence.series.ward != 3 || f.spendSequenceWard(12) {
		t.Fatal("При входящем уроне запас должен быть общим")
	}
}

func TestChainCommandCost(t *testing.T) {
	action := clientmeta.Action{ID: "CommandSkeletalFrostMagePlayer"}
	v := action.Timing(10)
	if v.Cast != 1.25 || v.Cost["Mana"] != 59 {
		t.Fatal(v)
	}
	v.Cost["Mana"] = 1
	if action.Timing(10).Cost["Mana"] != 59 {
		t.Fatal("Стоимость команды изменилась в каталоге")
	}
}

func TestRelatedCounter(t *testing.T) {
	f := &fight{seconds: 5}
	v := &reactionState{armed: true}
	a := &actionSeries{kind: "counter", reaction: v}
	f.chainState.active = []*actionSeries{a}
	if !f.counterHit() || v.armed || f.counterHit() {
		t.Fatal("Повторный ответ тени без нового применения")
	}
	v.armed = true
	v.stunned = true
	if f.counterHit() || v.armed {
		t.Fatal("Оглушение должно отменить ответ тени")
	}
}

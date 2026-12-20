package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestSequenceSupportCreditAndCooldown(t *testing.T) {
	f := &fight{seconds: 10}
	p := rotationPlan{fight: f}
	attack := func() *damageGroup {
		return &damageGroup{automatic: true, grantedAttack: true, damage: native.SkillDamage{
			Stats:  map[string]float64{"HitChance": 100, "CritChance": 50, "AverageDamage": 1},
			Target: native.Target{HitsPerUse: 1},
		}}
	}
	first, last, pet, trigger := attack(), attack(), attack(), attack()
	pet.minion = true
	trigger.damage.Stats["StoredUses"] = 1
	trigger.damage.Stats["Cooldown"] = 2
	v := &childAttack{hit: trigger, event: onManaCrit, chance: 1, delay: .1}
	v.stock.stock = 1
	owner := &damageGroup{children: []*childAttack{v}}
	p.registerSequence(owner, &actionSeries{owner: owner, hits: []*damageGroup{first, last, pet}}, &calculation.Result{})
	f.childHits(first, 0, 0)
	f.childHits(pet, 0, 0)
	f.childHits(trigger, 0, 0)
	if v.casts != 0 {
		t.Fatal("Чужое попадание завершило накопление вероятности")
	}
	f.childHits(last, 0, 0)
	if v.casts != 1 {
		t.Fatal("Два попадания с шансом 50% должны дать один запуск")
	}
	f.now = 1
	f.childHits(last, 0, 0)
	f.now = 2
	f.childHits(first, 0, 0)
	if v.casts != 1 {
		t.Fatal("Вероятность накопилась во время перезарядки")
	}
	f.childHits(last, 0, 0)
	if v.casts != 2 || len(f.attacks) != 2 {
		t.Fatal("Повторная атака не была запланирована ровно один раз")
	}
}

func TestSequenceSupportOwners(t *testing.T) {
	p := rotationPlan{fight: &fight{}}
	manual, passive := &damageGroup{}, &damageGroup{}
	for _, g := range []*damageGroup{manual, passive} {
		p.registerSequence(g, &actionSeries{owner: g, passiveOnly: g == passive}, &calculation.Result{})
	}
	owners := p.supportGroups()
	if len(owners) != 2 || owners[0] != manual || owners[1] != passive || len(p.manual) != 1 {
		t.Fatal("Пассивная серия должна учитываться один раз без ручной оплаты")
	}
}

func TestTriggerUsesDamageAction(t *testing.T) {
	for id, attack := range map[string]bool{
		chargedflameID: true, frostflameID: false, corpseCloudID: false,
		"Metadata/Items/Gem/SkillGemWolfLunarBlessing": true,
		"Metadata/Items/Gems/SkillGemWolfPounce":       true,
	} {
		if supportUsesAttack(id) != attack {
			t.Errorf("%s, ожидался признак атаки %t", id, attack)
		}
	}
}

package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func testResolve(t *testing.T) (*fight, *damageGroup) {
	t.Helper()
	f := &fight{seconds: 30}
	f.gems.stats = map[string]float64{}
	g := &damageGroup{index: 1, damage: native.SkillDamage{Stats: map[string]float64{"WeaponPhysicalMax": 9999, "WeaponPhysicalMin": 9999}}}
	g.damage.Mods.Add("CritChance", modifier.Base, 60, "spell.critical")
	g.damage.Mods.Add("CritBonus", modifier.Base, 100, "character.critical")
	g.damage.Mods.Add("Damage.spell", modifier.More, 700, "gear.spell")
	c := clientmeta.Actions("Metadata/Items/Gem/SupportGemDeadlyResolve")[0]
	f.prepareReaction(build.Model{}, &calculation.Result{Stats: f.gems.stats}, g, c, 10, "test")
	if g.resolve == nil {
		t.Fatal("Нет ответа Смертоносной решимости")
	}
	return f, g
}

func TestResolveDamage(t *testing.T) {
	_, g := testResolve(t)
	s := g.resolve.hit.hit.damage.Stats
	want := (76. + 114) / 2 * 1.89 * 1.05
	if s["CritChance"] != 5 || math.Abs(s["AverageDamage"]-want) > 1e-8 {
		t.Fatalf("Ответный удар получил параметры оружия или заклинания: %v", s)
	}
}

func TestResolveContinuousChannel(t *testing.T) {
	f, g := testResolve(t)
	g.channelResolve(0, .75)
	f.gems.advanceResolve(.75)
	g.channelResolve(.75, .25)
	f.gems.advanceResolve(1)
	g.channelResolve(1.25, .75)
	f.gems.advanceResolve(2)
	if f.gems.stats["DeadlyResolveStagesGained"] != 1 {
		t.Fatal("Разрыв поддержания должен сбрасывать только неполную стадию")
	}
	g.channelResolve(3, 5)
	f.gems.advanceResolve(8)
	if f.gems.stats["DeadlyResolvePeakStages"] != 3 || len(g.resolve.stages.ends) != 3 {
		t.Fatal("Превышено максимальное число стадий")
	}
	f.gems.advanceResolve(16)
	if len(g.resolve.stages.ends) != 2 {
		t.Fatal("Стадии должны истекать по отдельности")
	}
	f.gems.advanceResolve(18)
	if len(g.resolve.stages.ends) != 0 {
		t.Fatal("Осталась просроченная стадия")
	}
}

func TestResolveCooldown(t *testing.T) {
	f, g := testResolve(t)
	g.channelResolve(0, 3)
	f.gems.advanceResolve(3)
	g.resolve.inRange = false
	for _, f.now = range []float64{3, 3.2999, 3.3} {
		f.resolveRetaliation(0)
	}
	if g.resolve.hit.casts != 2 || len(g.resolve.stages.ends) != 1 || g.resolve.hit.hit.strikes != 0 {
		t.Fatal("За пределами дальности тратится стадия, во время перезарядки стадия остаётся")
	}
}

func TestGroundingRodBeam(t *testing.T) {
	arrow := damageGroup{id: "Metadata/Items/Gems/SkillGemLightningArrow", variant: 1, grounding: &childAttack{}}
	arc := damageGroup{id: "Metadata/Items/Gems/SkillGemArc"}
	if arrow.chainingBeam() || !arc.chainingBeam() {
		t.Fatal("Стрела не является цепным разрядом")
	}
	arrow.variant = 2
	if !arrow.chainingBeam() {
		t.Fatal("Не найден разряд от стрелы")
	}
	f := fight{}
	f.gems.stats = map[string]float64{}
	f.attachGroundingRod(&arrow)
	if f.gems.grounding != arrow.grounding {
		t.Fatal("Потерян источник электризации")
	}
	f.attachGroundingRod(&arc)
	if f.gems.grounding != nil {
		t.Fatal("Новая электризация другой группой сохранила старый стержень")
	}
}

func TestStolenWindow(t *testing.T) {
	v := &gemTrigger{id: beheadOne, part: clientmeta.Actions("Metadata/Items/Gems/SupportGemBehead")[0].Root.Parts[0]}
	v.rareFirst, v.rareRate = 2, 1./60
	v.stolen[2] = true
	f := fight{}
	f.gems.thefts = []*gemTrigger{v, v}
	for at, want := range map[float64]float64{1.99: 0, 2: 40, 31.99: 40, 32: 0, 61.99: 0, 62: 40} {
		f.now = at
		var gain [5]float64
		f.applyStolen(&gain)
		if gain != [5]float64{2: want} {
			t.Fatalf("Время %g, получено %v", at, gain)
		}
	}
}

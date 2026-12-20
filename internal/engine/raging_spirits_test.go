package engine

import (
	"math"
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestRagingSpiritProjectileSource(t *testing.T) {
	w, m := rotationModel(t)
	spirit := build.Gem{ID: "Metadata/Items/Gem/SkillGemRagingSpirits", Level: 10, Enabled: true}
	w.Gems = append(w.Gems, gem{ID: spirit.ID})
	m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{spirit}}, {Enabled: true, Gems: []build.Gem{rotationGem("SkillGemFireball", 10)}}}
	m.MainGroup = 2
	m.Config = map[string]build.ConfigValue{"campaignSpirit": {Value: "100"}, "rotationSeconds": {Value: "1.5"}}
	r := modelResult(t, w, m)
	if r.Stats["Group2Uses"] != 1 || r.Stats["RagingSpiritsSummoned"] != 1 || r.Stats["RagingSpiritsFinal"] != 1 {
		t.Fatal("Один огненный снаряд должен призвать одного духа", r.Stats["Group2Uses"], r.Stats["RagingSpiritsSummoned"], r.Stats["RagingSpiritsFinal"], r.Issues)
	}
	m.Groups[0].Enabled = false
	off := modelResult(t, w, m)
	if off.Stats["RagingSpiritsSummoned"] != 0 || off.Stats["RagingSpiritsFinal"] != 0 || off.Stats["FullDPS"] != r.Stats["FullDPS"] {
		t.Fatal("Отключённый источник не призывает духов; урон героя нельзя перенести духу")
	}
}

func TestRagingSpiritAreaSpell(t *testing.T) {
	w, m := rotationModel(t)
	spirit := build.Gem{ID: ragingSpiritsID, Level: 10, Enabled: true}
	area := build.Gem{ID: "Metadata/Items/Gems/SkillGemBunkerbuster", Level: 10, Enabled: true}
	w.Gems = append(w.Gems, gem{ID: spirit.ID}, gem{ID: area.ID, Damage: map[int][]any{10: {"physical", 100.0, 149.0}}})
	m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{spirit}}, {Enabled: true, Gems: []build.Gem{area}}}
	m.MainGroup = 2
	m.Config = map[string]build.ConfigValue{"campaignSpirit": {Value: "100"}, "rotationSeconds": {Value: "1"}}
	r := modelResult(t, w, m)
	if r.Stats["Group2Uses"] <= 0 || r.Stats["RagingSpiritsSummoned"] != r.Stats["Group2Uses"] {
		t.Fatal("Площадь радиусом 20 создаёт одного духа за применение", r.Stats["Group2Uses"], r.Stats["RagingSpiritsSummoned"], r.Issues)
	}
}

func TestRagingSpiritUsesOwnAttack(t *testing.T) {
	w, m := rotationModel(t)
	spirit := build.Gem{ID: ragingSpiritsID, Level: 10, Enabled: true}
	w.Gems = append(w.Gems, gem{ID: spirit.ID})
	m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{spirit}}, {Enabled: true, Gems: []build.Gem{rotationGem("SkillGemFireball", 10)}}}
	m.MainGroup = 2
	m.Config = map[string]build.ConfigValue{"campaignSpirit": {Value: "100"}, "rotationSeconds": {Value: "3"}, "enemyFireResist": {Value: "0"}, "enemyArmour": {Value: "0"}}
	base := modelResult(t, w, m)
	if base.Stats["RagingSpiritAttacks"] < 1 || base.Stats["Group1ImpactDPS"] <= 0 {
		t.Fatal("Призванный дух должен атаковать собственным уроном", base.Stats["RagingSpiritAttacks"], base.Stats["Group1ImpactDPS"], base.Issues)
	}
	for _, issue := range base.Issues {
		if strings.Contains(issue.Path, ragingSpiritsID) && issue.Message == "Не рассчитаны действия призванного существа." {
			t.Fatal("Предупреждение должно описывать оставшиеся ограничения атаки духа", issue)
		}
	}
	if math.Abs(base.Stats["RagingSpiritAttackInterval"]-1/1.4) > 1e-8 {
		t.Fatal("Не учтены интервал и модификатор скорости духа", base.Stats["RagingSpiritAttackInterval"])
	}
	m.Config["enemyFireResist"] = build.ConfigValue{Value: "50"}
	resisted := modelResult(t, w, m)
	if math.Abs(resisted.Stats["Group1ImpactDPS"]-base.Stats["Group1ImpactDPS"]*.65) > 1e-8 {
		t.Fatal("Дух должен преобразовывать 70% физического урона в огонь", resisted.Stats["Group1ImpactDPS"], base.Stats["Group1ImpactDPS"])
	}
	m.Config["enemyFireResist"] = build.ConfigValue{Value: "0"}
	m.Config["customMods"] = build.ConfigValue{Value: "Minions deal 100% increased Damage"}
	boost := modelResult(t, w, m)
	if boost.Stats["Group1ImpactDPS"] <= base.Stats["Group1ImpactDPS"] {
		t.Fatal("Урон приспешников должен усиливать атаку духа", base.Stats["Group1ImpactDPS"], boost.Stats["Group1ImpactDPS"], boost.Issues)
	}
	m.Config["customMods"] = build.ConfigValue{Value: "40% increased Elemental Damage with Attacks"}
	player := modelResult(t, w, m)
	if player.Stats["Group1ImpactDPS"] != base.Stats["Group1ImpactDPS"] {
		t.Fatal("Урон атак героя не должен усиливать атаку духа")
	}
	m.Config["customMods"] = build.ConfigValue{Value: "Minions have 100% increased Attack and Cast Speed"}
	fast := modelResult(t, w, m)
	if math.Abs(fast.Stats["RagingSpiritAttackInterval"]-base.Stats["RagingSpiritAttackInterval"]/2) > 1e-8 || fast.Stats["RagingSpiritAttacks"] <= base.Stats["RagingSpiritAttacks"] {
		t.Fatal("Скорость приспешников должна сокращать интервал атак духа", fast.Stats["RagingSpiritAttackInterval"], fast.Stats["RagingSpiritAttacks"])
	}
}

func TestRagingSpiritLimitsAndExpiry(t *testing.T) {
	v := &ragingSpirits{limit: 10, perCast: 2, duration: 5}
	f := fight{gems: gemTimeline{raging: v}}
	g := &damageGroup{id: "Metadata/Items/Gem/SkillGemFireball", uses: 1, damage: native.SkillDamage{Stats: map[string]float64{"HitChance": 100}}}
	for range 3 {
		f.ragingProjectileHit(g)
	}
	if v.summoned != 2 || len(v.windows.ends) != 2 {
		t.Fatal("Предел призыва за применение", v.summoned, v.windows.ends)
	}
	f.now = 5
	g.uses++
	f.ragingProjectileHit(g)
	if v.summoned != 3 || len(v.windows.ends) != 1 {
		t.Fatal("Предыдущие духи должны исчезнуть через пять секунд", v.summoned, v.windows.ends)
	}
	g.automatic = true
	g.uses++
	f.ragingProjectileHit(g)
	if v.summoned != 3 {
		t.Fatal("Автоматическое срабатывание не является самостоятельным применением")
	}
}

func TestRagingSpiritAttackBoundaries(t *testing.T) {
	attack := &damageGroup{actor: &actorHit{interval: 1}}
	v := &ragingSpirits{hit: attack, duration: 2}
	f := &fight{seconds: 1}
	v.scheduleAttacks(f, 1)
	if len(f.attacks) != 1 || f.attacks[0].at != 1 {
		t.Fatal("Атака на границе боя должна быть учтена", f.attacks)
	}
	f = &fight{seconds: 3}
	v.scheduleAttacks(f, 1)
	if len(f.attacks) != 1 || f.attacks[0].at != 1 {
		t.Fatal("Атака на границе исчезновения духа не должна срабатывать", f.attacks)
	}
}

func TestRagingSpiritInterleavedCasts(t *testing.T) {
	v := &ragingSpirits{limit: 10, perCast: 2, duration: 5}
	f := fight{gems: gemTimeline{raging: v}}
	a := &damageGroup{id: "Metadata/Items/Gem/SkillGemFireball", uses: 1, damage: native.SkillDamage{Stats: map[string]float64{"HitChance": 100}}}
	b := &damageGroup{id: a.id, uses: 1, damage: a.damage}
	f.ragingProjectileHit(a)
	f.ragingProjectileHit(b)
	f.ragingProjectileHit(a)
	f.ragingProjectileHit(a)
	if v.summoned != 3 {
		t.Fatal("Предел на применение должен сохраняться между попаданиями разных источников", v.summoned)
	}
}

func TestRagingSpiritMultipleProjectileHits(t *testing.T) {
	v := &ragingSpirits{limit: 10, perCast: 2, duration: 5}
	f := fight{gems: gemTimeline{raging: v}}
	g := &damageGroup{id: "Metadata/Items/Gem/SkillGemFireball", uses: 1, damage: native.SkillDamage{Stats: map[string]float64{"HitChance": 100}, Target: native.Target{HitsPerUse: 3}}}
	f.ragingProjectileHit(g)
	if v.summoned != 2 {
		t.Fatal("Несколько попаданий снарядов должны учитывать общий предел применения", v.summoned)
	}
}

func TestRagingSpiritAreaAndProjectileShareLimit(t *testing.T) {
	v := &ragingSpirits{limit: 10, perCast: 2, duration: 5, step: 15}
	f := fight{gems: gemTimeline{raging: v}}
	g := &damageGroup{id: "Metadata/Items/Gem/SkillGemFireball", uses: 1, damage: native.SkillDamage{Stats: map[string]float64{"HitChance": 100, "SkillRadius": 30}}}
	f.fromCast(g)
	f.ragingProjectileHit(g)
	if v.summoned != 2 {
		t.Fatal("Площадь и попадания одного применения разделяют предел двух духов", v.summoned)
	}
}

func TestRagingSpiritCappedHitDoesNotAccumulate(t *testing.T) {
	v := &ragingSpirits{limit: 10, perCast: 2, duration: 5, step: 15}
	f := fight{gems: gemTimeline{raging: v}}
	g := &damageGroup{id: "Metadata/Items/Gem/SkillGemFireball", uses: 1, damage: native.SkillDamage{Stats: map[string]float64{"HitChance": 50, "SkillRadius": 30}}}
	f.fromCast(g)
	f.ragingProjectileHit(g)
	if v.credit != 0 {
		t.Fatal("Попадание сверх предела не должно учитываться для следующего применения", v.credit)
	}
}

func TestRagingSpiritFullPoolDoesNotAccumulate(t *testing.T) {
	v := &ragingSpirits{limit: 1, perCast: 2, duration: 5, step: 15}
	f := fight{gems: gemTimeline{raging: v}}
	g := &damageGroup{id: "Metadata/Items/Gem/SkillGemFireball", uses: 1, damage: native.SkillDamage{Stats: map[string]float64{"HitChance": 50, "SkillRadius": 15}}}
	f.fromCast(g)
	g.uses++
	f.ragingProjectileHit(g)
	if v.credit != 0 {
		t.Fatal("Попадание при заполненном пределе не должно учитываться позже", v.credit)
	}
}

func TestRagingSpiritAreaRadius(t *testing.T) {
	v := &ragingSpirits{limit: 10, perCast: 2, duration: 5, step: 15}
	f := fight{gems: gemTimeline{raging: v}}
	g := &damageGroup{id: "Metadata/Items/Gem/SkillGemFireball", uses: 1, damage: native.SkillDamage{Stats: map[string]float64{"SkillRadius": 14}}}
	f.fromCast(g)
	if v.summoned != 0 {
		t.Fatal("Неполная ступень радиуса не создаёт духа")
	}
	g.damage.Stats["SkillRadius"] = 15
	g.uses++
	f.fromCast(g)
	if v.summoned != 1 {
		t.Fatal("За каждые 15 единиц радиуса создаётся один дух", v.summoned)
	}
	g.id = "Metadata/Items/Gems/SkillGemFrostBomb"
	g.uses++
	f.fromCast(g)
	if v.summoned != 1 {
		t.Fatal("Холодные чары не призывают огненных духов")
	}
}

func TestRagingSpiritReservationAndQuality(t *testing.T) {
	w, m := rotationModel(t)
	spirit := build.Gem{ID: ragingSpiritsID, Level: 10, Quality: 20, Enabled: true}
	w.Gems = append(w.Gems, gem{ID: spirit.ID})
	m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{spirit}}, {Enabled: true, Gems: []build.Gem{rotationGem("SkillGemFireball", 10)}}}
	m.MainGroup = 2
	m.Config = map[string]build.ConfigValue{"campaignSpirit": {Value: "100"}, "rotationSeconds": {Value: "1.5"}}
	r := modelResult(t, w, m)
	if r.Stats["RagingSpiritsLimit"] != 12 || r.Stats["RagingSpiritsDuration"] != 5 {
		t.Fatal("Качество и длительность берутся из данных клиента", r.Stats["RagingSpiritsLimit"], r.Stats["RagingSpiritsDuration"])
	}
	for _, issue := range r.Issues {
		if strings.Contains(issue.Path, ragingSpiritsID) && strings.HasSuffix(issue.Path, ".quality") && issue.Code == "unsupported" {
			t.Fatal("Учтённое качество ошибочно отмечено как неподдерживаемое", issue)
		}
	}
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "0"}
	if r := modelResult(t, w, m); r.Stats["RagingSpiritsSummoned"] != 0 {
		t.Fatal("Духи не призываются при нехватке ресурса духа")
	}
}

func TestRagingSpiritSupportedQuality(t *testing.T) {
	w, m := rotationModel(t)
	spirit := build.Gem{ID: ragingSpiritsID, Level: 10, Quality: 5, Enabled: true}
	support := build.Gem{ID: "Metadata/Items/Gem/SupportGemDiallasDesire", Level: 1, Enabled: true}
	w.Gems = append(w.Gems, gem{ID: spirit.ID}, gem{ID: support.ID, Support: true})
	m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{spirit, support}}, {Enabled: true, Gems: []build.Gem{rotationGem("SkillGemFireball", 10)}}}
	m.MainGroup = 2
	m.Config = map[string]build.ConfigValue{"campaignSpirit": {Value: "100"}, "rotationSeconds": {Value: "3"}}
	r := modelResult(t, w, m)
	if r.Stats["RagingSpiritsLimit"] != 11 {
		t.Fatal("Качество от поддержки должно влиять на предел духов", r.Stats["RagingSpiritsLimit"], r.Issues)
	}
	m.Groups[0].Gems = []build.Gem{{ID: ragingSpiritsID, Level: 11, Quality: 10, Enabled: true}}
	plain := modelResult(t, w, m)
	if r.Stats["Group1ImpactDPS"] <= 0 || math.Abs(r.Stats["Group1ImpactDPS"]-plain.Stats["Group1ImpactDPS"]) > 1e-8 {
		t.Fatal("Повышенный поддержкой уровень должен определять урон духа", r.Stats["Group1ImpactDPS"], plain.Stats["Group1ImpactDPS"])
	}
}

func TestRagingSpiritFireballRing(t *testing.T) {
	w, m := rotationModel(t)
	spirit := build.Gem{ID: ragingSpiritsID, Level: 10, Enabled: true}
	w.Gems = append(w.Gems, gem{ID: spirit.ID})
	m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{spirit}}, {Enabled: true, Gems: []build.Gem{rotationGem("SkillGemFireball", 10)}}}
	m.MainGroup = 2
	m.Config = map[string]build.ConfigValue{"campaignSpirit": {Value: "100"}, "rotationSeconds": {Value: "1.5"}, "fireInfusions": {Value: "1"}, "fireboltHits": {Value: "3"}}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"RagingSpiritsSummoned": 2, "Group2Uses": 1, "FireboltHits": 3})
}

func TestRagingSpiritMetaCast(t *testing.T) {
	w, m := rotationModel(t)
	spirit := build.Gem{ID: ragingSpiritsID, Level: 10, Enabled: true}
	w.Gems = append(w.Gems, gem{ID: spirit.ID})
	m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{spirit}}}
	m.MainGroup = 1
	m.Config = map[string]build.ConfigValue{
		"campaignSpirit": {Value: "100"}, "rotationSeconds": {Value: "4"},
		"enemyAilmentThreshold": {Value: "100"}, "ragingMetaCastRate": {Value: "1"},
		"ragingMetaRadius": {Value: "1.49"},
	}
	if modelResult(t, w, m).Stats["RagingMetaSummoned"] != 0 {
		t.Fatal("Область меньше 1,5 м не должна призывать духа")
	}
	m.Config["ragingMetaRadius"] = build.ConfigValue{Value: "1.5"}
	area := modelResult(t, w, m).Stats
	if area["RagingMetaSummoned"] != 4 || area["RagingSpiritIgniteDPS"] <= 0 {
		t.Fatal("При радиусе 1,5 м нужен один дух за применение и поджог от его атак", area["RagingMetaSummoned"], area["RagingSpiritIgniteDPS"])
	}
	m.Config["ragingMetaProjectileHits"] = build.ConfigValue{Value: "6"}
	both := modelResult(t, w, m).Stats
	if both["RagingMetaSummoned"] != 8 || both["RotationManaSpent"] != 0 {
		t.Fatal("Область и снаряды делят предел призыва без расхода маны героя", both["RagingMetaSummoned"], both["RotationManaSpent"])
	}
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "0"}
	if modelResult(t, w, m).Stats["RagingMetaSummoned"] != 0 {
		t.Fatal("Без запаса духа призыва быть не должно")
	}
}

func TestSpiritApproachAndExpiry(t *testing.T) {
	w, m := rotationModel(t)
	w.Gems = append(w.Gems, gem{ID: ragingSpiritsID})
	m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{{ID: ragingSpiritsID, Level: 10, Enabled: true}}}}
	m.MainGroup = 1
	m.Config = map[string]build.ConfigValue{
		"campaignSpirit": {Value: "100"}, "rotationSeconds": {Value: "4"},
		"ragingMetaCastRate": {Value: "1"}, "ragingMetaRadius": {Value: "1.5"},
	}
	for _, tc := range []struct {
		distance    string
		delay, hits float64
	}{{"1.2", 0, 7}, {"5.7", 1, 3}, {"23.7", 5, 0}} {
		m.Config["ragingDistance"] = build.ConfigValue{Value: tc.distance}
		s := modelResult(t, w, m).Stats
		if math.Abs(s["RagingSpiritApproachSeconds"]-tc.delay) > 1e-8 || s["RagingSpiritAttacks"] != tc.hits || s["RagingSpiritsSummoned"] != 4 {
			t.Fatal(tc.distance, s["RagingSpiritApproachSeconds"], s["RagingSpiritAttacks"], s["RagingSpiritsSummoned"])
		}
	}
	m.Config["customMods"] = build.ConfigValue{Value: "Minions have 100% increased Movement Speed"}
	s := modelResult(t, w, m).Stats
	if s["RagingSpiritSpeed"] != 9 || s["RagingSpiritApproachSeconds"] != 2.5 {
		t.Fatal("Путь духа должен зависеть от его скорости", s["RagingSpiritSpeed"], s["RagingSpiritApproachSeconds"])
	}
}

func TestSpiritReplacementKeepsOtherAttacker(t *testing.T) {
	h := &actorHit{interval: 1}
	h.parts.Add("Physical", 10)
	g := &damageGroup{id: ragingSpiritsID, actor: h}
	v := &ragingSpirits{limit: 2, perCast: 2, duration: 5, replace: true, hit: g}
	f := &fight{seconds: 1.1, gems: gemTimeline{raging: v}}
	v.summon(f, &damageGroup{uses: 1}, 2)
	f.now = .5
	v.summon(f, &damageGroup{uses: 1}, 1)
	if v.replaced != 1 || len(f.attacks) != 1 {
		t.Fatal(v.replaced, len(f.attacks))
	}
	f.now = 1
	f.resolveActorHit(f.attacks[0])
	if g.strikes != 1 {
		t.Fatal("Отменить нужно только один удар", g.strikes)
	}
}

func TestRagingSpiritPursuit(t *testing.T) {
	w, m := rotationModel(t)
	w.Gems = append(w.Gems, gem{ID: ragingSpiritsID})
	m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{{ID: ragingSpiritsID, Level: 10, Enabled: true}}}}
	m.MainGroup = 1
	m.Config = map[string]build.ConfigValue{
		"campaignSpirit": {Value: "100"}, "rotationSeconds": {Value: "4"},
		"ragingMetaCastRate": {Value: "1"}, "ragingMetaRadius": {Value: "1.5"},
	}
	for _, tc := range []struct {
		distance, speed string
		seconds, hits   float64
	}{{"5.7", "1.5", 3.5, 2}, {"5.7", "4.5", 0, 0}, {"1.2", "4.5", 5, 7}, {"0.2", "5.5", 1, 3}, {"1.2", "5.5", 0, 0}} {
		m.Config["ragingDistance"] = build.ConfigValue{Value: tc.distance}
		m.Config["ragingTargetSpeed"] = build.ConfigValue{Value: tc.speed}
		r := modelResult(t, w, m)
		checkValues(t, r, map[string]float64{"RagingSpiritContactSeconds": tc.seconds, "RagingSpiritAttacks": tc.hits, "RagingSpiritsSummoned": 4})
	}
}

func TestRagingSpiritSupportScope(t *testing.T) {
	w, m := rotationModel(t)
	spirit := build.Gem{ID: ragingSpiritsID, Level: 10, Enabled: true}
	w.Gems = append(w.Gems, gem{ID: spirit.ID})
	m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{spirit}}, {Enabled: true, Gems: []build.Gem{rotationGem("SkillGemFireball", 10)}}}
	m.MainGroup = 2
	m.Config = map[string]build.ConfigValue{"campaignSpirit": {Value: "100"}, "rotationSeconds": {Value: "5"}}
	plain := modelResult(t, w, m)
	for _, name := range []string{"MinionMastery", "OverabundanceTwo", "MinionMeleeSplashTwo"} {
		support := rotationGem("SupportGem"+name, 1)
		w.Gems = append(w.Gems, gem{ID: support.ID, Support: true})
		m.Groups[0].Gems = append(m.Groups[0].Gems, support)
	}
	m.Config["customMods"] = build.ConfigValue{Value: "+2 to Limit of Minions summoned by Temporary Minion Skills\n20% increased Minion Duration\n+1 to Level of all Minion Skills"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"RagingSpiritGemLevel": 12, "RagingSpiritsLimit": 13, "RagingSpiritsDuration": 3.6,
		"Group2ImpactDPS": plain.Stats["Group2ImpactDPS"], "RagingSpiritSplashRadiusMetres": 1.5 * math.Sqrt(1.2),
		"RagingSpiritSplashHitBeforeDefence": r.Stats["RagingSpiritHitBeforeDefence"]})
	if r.Stats["RagingSpiritHitBeforeDefence"] <= plain.Stats["RagingSpiritHitBeforeDefence"] {
		t.Fatal("Прибавка уровня не повысила урон духа", r.Issues)
	}
}

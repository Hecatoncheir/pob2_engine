package engine

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type flaskFixture struct {
	Client, Tree   string
	Level, Quality int
	Conditions     map[string]string
	PerThrow       map[string]float64
	Skills         map[string]map[string]float64
}

func flaskModel(t *testing.T, variant string) (*Workbench, build.Model, flaskFixture) {
	t.Helper()
	var ref flaskFixture
	data, err := os.ReadFile("../../testdata/native/concoctions.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &ref); err != nil {
		t.Fatal(err)
	}
	if v := LeagueVersion(); v.Client != ref.Client || v.Tree != ref.Tree {
		t.Fatal(v)
	}
	w, m, _ := boltBuild(t)
	w.Items = append(w.Items, flaskBases()...)
	id := "Metadata/Items/Gem/SkillGemAscendancy" + variant + "Concoction"
	w.Gems = append(w.Gems, gem{ID: id})
	m.Groups = []build.Group{boltGroup(id)}
	m.Groups[0].Gems[0].Level = ref.Level
	m.Groups[0].Gems[0].Quality = ref.Quality
	m.Items = append(m.Items, build.Item{ID: 3, Raw: "Item Class: Mana Flasks\nRarity: NORMAL\nUltimate Mana Flask\n--------\nConsumes 10 of 75 Charges on use"})
	m.Slots["Flask 2"] = 3
	m.Config = map[string]build.ConfigValue{}
	for k, v := range ref.Conditions {
		m.Config[k] = build.ConfigValue{Value: v}
	}
	return w, m, ref
}

func TestConcoctionValuesWithoutWeapon(t *testing.T) {
	for _, name := range []string{"Explosive", "Fulminating", "Shattering", "Bleeding", "Poisonous"} {
		t.Run(name, func(t *testing.T) {
			w, m, ref := flaskModel(t, name)
			r := modelResult(t, w, m)
			checkValues(t, r, ref.PerThrow)
			checkValues(t, r, ref.Skills[name])
			if r.Stats["FullDPS"] <= 0 {
				t.Fatal(r.Issues)
			}
			m.WeaponSet = 2
			checkValues(t, modelResult(t, w, m), map[string]float64{"FullDPS": r.Stats["FullDPS"]})
			delete(m.Slots, "Flask 2")
			empty := modelResult(t, w, m)
			if empty.Stats["Group1Uses"] != 0 || empty.Stats["ManaFlaskChargeMisses"] == 0 {
				t.Fatal("бросок без флакона", empty.Issues)
			}
		})
	}
}

func TestFlaskChargeBudget(t *testing.T) {
	f := fight{chargeFlask: 9, flasks: flaskBudget{manaCap: 10, life: 5, lifeCap: 6, manaRate: 2, lifeRate: 1}}
	g := damageGroup{flask: flaskUse{life: 6, mana: 8}}
	g.damage.Stats = map[string]float64{"FlaskThrowCost": 5}
	if !f.pay(&g) || f.chargeFlask != 0 || f.flasks.life != 0 || f.flasks.lifeSpent != 5 || f.chargesSpent != 9 {
		t.Fatal("поддержка не учла обязательный расход")
	}
	f.refillFlasks(2.4)
	f.now = 2.4
	if f.pay(&g) || f.flasks.life != 2 || f.chargeFlask != 4 {
		t.Fatal("частичное списание при пропуске")
	}
	f.refillFlasks(2.5)
	if !f.pay(&g) || f.chargesSpent != 14 || f.flasks.lifeSpent != 7 {
		t.Fatal("не учтено восстановление зарядов")
	}
}

func TestAcidRequiresPoisonedTarget(t *testing.T) {
	w, m, _ := flaskModel(t, "Poisonous")
	delete(m.Config, "targetPoisonStacks")
	clean := modelResult(t, w, m)
	if clean.Stats["Group1AcidClouds"] != 0 || clean.Stats["FullAilmentDPS"] != 0 {
		t.Fatal("облако без яда")
	}
	m.Config["targetPoisonStacks"] = build.ConfigValue{Value: "1"}
	one := modelResult(t, w, m)
	m.Config["targetPoisonStacks"] = build.ConfigValue{Value: "3"}
	three := modelResult(t, w, m)
	if one.Stats["FullAilmentDPS"] <= 0 || one.Stats["FullAilmentDPS"] >= three.Stats["FullAilmentDPS"] {
		t.Fatal("число превращённых ядов не влияет на урон")
	}
}

func TestPoisonTransformationRestoresDuration(t *testing.T) {
	p := poisonSeries{}
	owner := &damageGroup{}
	hit := native.PoisonHit{Seconds: 2, DPS: 10, Limit: 1}
	p.add(owner, hit, 1)
	p.advance(1)
	if p.convert(1) != 1 || p.convert(1) != 0 {
		t.Fatal("повторное превращение яда")
	}
	p.add(owner, hit, 1)
	p.advance(4)
	if owner.poisonDamage != 50 {
		t.Fatal(owner.poisonDamage)
	}
}

func TestExplosiveConcoctionSecondaryTargets(t *testing.T) {
	w, m, _ := flaskModel(t, "Explosive")
	many := modelResult(t, w, m)
	delete(m.Config, "nearbyIgnitedEnemies")
	one := modelResult(t, w, m)
	if many.Stats["NearbyTargetDPS"] <= 0 || one.Stats["NearbyTargetDPS"] != 0 || one.Stats["FullDPS"] != many.Stats["FullDPS"] {
		t.Fatal("малые бутыли не должны повторно задевать исходную цель")
	}
}

func TestDetonatorConsumesAcidClouds(t *testing.T) {
	w, m, _ := flaskModel(t, "Poisonous")
	const id = "Metadata/Items/Gem/SkillGemExplosiveGrenade"
	w.Gems = append(w.Gems, gem{ID: id})
	m.Groups = append(m.Groups, boltGroup(id))
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "10"}
	r := modelResult(t, w, m)
	s := r.Stats
	if s["Group1AcidExplosions"] <= 0 || s["Group1AcidExplosions"] > s["Group1AcidClouds"] || s["Group1AcidicConcoctionCloudExplosionPlayerDPS"] <= 0 {
		t.Fatal(s["Group1AcidExplosions"], s["Group1AcidClouds"], r.Issues)
	}
	assertDamageBins(t, r.CombatLog)
	delete(m.Config, "targetPoisonStacks")
	clean := modelResult(t, w, m)
	if clean.Stats["Group1AcidExplosions"] != 0 || clean.Stats["FullDPS"] >= s["FullDPS"] {
		t.Fatal("взрыв без облака или его урон потерян в ротации")
	}
}

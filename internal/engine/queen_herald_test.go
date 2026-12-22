package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestQueenHeraldOnlyExplodesOnKillsWithBloodLoss(t *testing.T) {
	w, m := maceBuild(t)
	const id = "Metadata/Items/Gems/SkillGemUniqueAtziriHerald"
	const gloves = "Moulded Mitts"
	w.Items = append(w.Items, baseItem{Name: gloves, Slots: []string{"Gloves"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Armours/Gloves/FourGlovesStr5",
	}})
	w.Gems = append(w.Gems, gem{ID: id})
	m.Items = append(m.Items, build.Item{ID: 3, Raw: "Rarity: UNIQUE\nAtziri's Acuity\n" + gloves})
	m.Slots["Gloves"] = 3
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "100"}
	m.Config["baseKills"] = build.ConfigValue{Value: "2"}
	m.Config["bloodLossOnKill"] = build.ConfigValue{Value: "200"}
	m.Config["nearbyEnemies"] = build.ConfigValue{Value: "3"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "5"}
	baseline := modelResult(t, w, m).Stats["FullDPS"]
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{{ID: id, Level: 10, Enabled: true}}})
	low := modelResult(t, w, m)
	checkValues(t, low, map[string]float64{
		"QueenHeraldExplosionPct": 15, "QueenHeraldExplosionRadius": 15,
		"QueenHeraldExplosionAverage": 30, "NearbyPhysicalExplosionDamage": 60,
		"NearbyRawExplosionDPS": 36, "FullDPS": baseline, "QueenHeraldDestroyedCorpses": 2,
	})
	if low.Stats["HeraldBloodMagnitude"] != 0 {
		t.Fatal("Появилось усиление кровотечения обычного Вестника крови")
	}
	m.Config["enemyRare"] = build.ConfigValue{Value: "true"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"QueenHeraldRemainingCorpses": 2})
	delete(m.Config, "enemyRare")
	g := &m.Groups[1].Gems[0]
	g.Level, g.Quality = 20, 20
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"QueenHeraldExplosionPct": 25, "QueenHeraldExplosionAverage": 55,
		"NearbyPhysicalExplosionDamage": 110, "FullDPS": baseline,
	})
	m.Config["bloodLossOnKill"] = build.ConfigValue{Value: "0"}
	if modelResult(t, w, m).Stats["NearbyPhysicalExplosionDamage"] != 0 {
		t.Fatal("Получен урон взрыва без накопленной кровопотери")
	}
	m.Config["bloodLossOnKill"] = build.ConfigValue{Value: "200"}
	m.Config["nearbyEnemies"] = build.ConfigValue{Value: "0"}
	if modelResult(t, w, m).Stats["NearbyRawExplosionDPS"] != 0 {
		t.Fatal("Получен урон взрыва без цели в области")
	}
	m.Config["nearbyEnemies"] = build.ConfigValue{Value: "3"}
	delete(m.Slots, "Gloves")
	without := modelResult(t, w, m)
	if without.Stats["QueenHeraldExplosionPct"] != 0 || without.Stats["NearbyPhysicalExplosionDamage"] != 0 {
		t.Fatal("Взрыв рассчитан без уникальных перчаток")
	}
	checkValues(t, without, map[string]float64{"FullDPS": baseline})
}

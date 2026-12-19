package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestMountedChargeGloryReadiness(t *testing.T) {
	w, m := rotationModel(t)
	g := build.Gem{ID: "Metadata/Items/Gem/SkillGemMountedCharge", Level: 10, Enabled: true}
	w.Gems = append(w.Gems, gem{ID: g.ID})
	m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{g}}}
	m.Config = map[string]build.ConfigValue{"initialGlory": {Value: "99"}}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"MountedGloryRequired": 100, "MountedInitialGlory": 99, "MountedGloryReady": 0})
	m.Config["initialGlory"] = build.ConfigValue{Value: "100"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"MountedGloryRequired": 100, "MountedInitialGlory": 100, "MountedGloryReady": 1})
}

func TestMountedReturnAndAura(t *testing.T) {
	p := ridePath{speed: 5, duration: 3, turn: 8}
	if times := p.contacts(4, 2); len(times) != 2 || times[0] != .4 || times[1] != 2 {
		t.Fatal(times)
	}
	if hits := p.contacts(6, 2); len(hits) != 1 {
		t.Fatal("Без выхода из области нет второго столкновения", hits)
	}
	if hits := p.contacts(11, 2); len(hits) != 0 {
		t.Fatal("Враг за поворотом", hits)
	}
	if v := p.coverage(1, 2, 5); v != 6 {
		t.Fatal("Путь к союзнику и обратно, затем установка знамени", v)
	}
	if v := p.coverage(11, 2, 5); v != 0 {
		t.Fatal("Союзник вне области", v)
	}
	h := activeGuardState{threshold: 100, projectile: true}
	a := mountedAura{start: 1, until: 3, threshold: 50, stun: 50}
	s := map[string]float64{"EstimatedHitTaken": 120}
	if h.stunWithBanner(s, 1, a) || s["GuardStunBuildupPct"] != 80 || a.bonus(1) != 50 {
		t.Fatal(s)
	}
	s["GuardStunBuildupPct"] = 0
	if !h.stunWithBanner(s, 3, a) || a.bonus(3) != 0 {
		t.Fatal(s)
	}
}

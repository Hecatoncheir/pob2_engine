package engine

import "testing"

func channelFixture(t *testing.T) *damageGroup {
	t.Helper()
	r := supportCase(t, "Overchannel", nil)
	checkValues(t, r, map[string]float64{"OverchannelThresholdMS": 1500, "OverchannelMorePct": 15, "OverchannelWindowMS": 1000})
	g := &damageGroup{id: "Metadata/Items/Gem/SkillGemBonestorm"}
	g.damage.Stats = r.Stats
	return g
}

func TestOverchannelContinuousHoldAndTransfer(t *testing.T) {
	g := channelFixture(t)
	f := fight{}
	c := &f.overchannel
	c.use(g, 0)
	f.now = 1.49
	if f.overchannelFactor(g) != 1 {
		t.Fatal("Усиление раньше порога")
	}
	c.finish(g, f.now)
	c.use(g, f.now)
	f.now = 1.5
	if f.overchannelFactor(g) != 1.15 {
		t.Fatal("Поддержание прервано на границе последовательных действий")
	}
	c.finish(g, f.now)
	auto := &damageGroup{automatic: true}
	c.use(auto, 1.6)
	next := &damageGroup{id: frostboltID}
	c.use(next, 2.49)
	if f.overchannelFactor(auto) != 1 || f.overchannelFactor(next) != 1.15 {
		t.Fatal("Усиление должно переходить на первое ручное применение")
	}
	c.use(next, 2.5)
	if f.overchannelFactor(next) != 1 {
		t.Fatal("Повторная передача усиления")
	}
}

func TestOverchannelInterruptedOrExpired(t *testing.T) {
	g := channelFixture(t)
	for _, tc := range []struct {
		end, next float64
		skill     string
	}{
		{1.49, 1.5, frostboltID}, {1.5, 2.5, frostboltID}, {1.5, 1.5, g.id},
	} {
		f := fight{}
		c := &f.overchannel
		c.use(g, 0)
		c.finish(g, tc.end)
		next := &damageGroup{id: tc.skill}
		c.use(next, tc.next)
		if f.overchannelFactor(next) != 1 {
			t.Errorf("Неожиданный перенос %+v", tc)
		}
	}
	f := fight{now: 1.55}
	f.overchannel.use(g, 0)
	f.overchannel.finish(g, 1)
	f.overchannel.use(g, 1.2)
	if f.overchannelFactor(g) != 1 {
		t.Fatal("Сохранено время до прерывания")
	}
}

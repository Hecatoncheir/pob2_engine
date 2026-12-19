package engine

import "github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"

const overchannelAction = "SupportOverchannelPlayer"
const overchannelDuration = "support_overflowing_channel_base_duration_ms"

func overchannelLink(c clientmeta.Chain) bool {
	if len(c.Linked) != 1 || c.Linked[0].ID != "TriggeredOverchannelPlayer" || len(c.Linked[0].Parts) != 1 {
		return false
	}
	p := c.Linked[0].Parts[0]
	return len(actionKeys(p)) == 2 && p.Has("skill_triggered_by_support_which_grants_it") && p.Stats[overchannelDuration] > 0
}

// Граница удержания определяется реально оплаченными действиями ротации.
// Автоматические срабатывания не расходуют усиление следующего умения.
type overchannelState struct {
	source, receiver *damageGroup
	start, end, more float64
	paid             bool
}

func (c *overchannelState) use(g *damageGroup, now float64) {
	if g.automatic || g.minion {
		return
	}
	c.receiver = nil
	s := g.damage.Stats
	if s["OverchannelThresholdMS"] > 0 {
		if c.source != g || now > c.end+timeEpsilon {
			c.start = now
		}
		c.source, c.end, c.more, c.paid = g, now, s["OverchannelMorePct"], true
		return
	}
	if c.source == nil {
		return
	}
	limit := c.end + c.source.damage.Stats["OverchannelWindowMS"]/1000
	if c.ready(c.end) && now < limit && !clientmeta.HasTag(g.id, "Channel") && !clientmeta.HasTag(g.id, "Channelling") {
		c.receiver = g
	}
	c.source = nil
}

func (c *overchannelState) ready(now float64) bool {
	return now+timeEpsilon >= c.start+c.source.damage.Stats["OverchannelThresholdMS"]/1000
}

func (c *overchannelState) finish(g *damageGroup, now float64) {
	if c.source == g && c.paid {
		c.end, c.paid = now, false
	}
}

func (f *fight) overchannelFactor(g *damageGroup) float64 {
	c := &f.overchannel
	switch {
	case c.receiver == g:
		f.gems.add("OverchannelTransferredHits", 1)
	case c.source == g && c.ready(f.now):
		f.gems.add("OverchannelBoostedHits", 1)
	default:
		return 1
	}
	return 1 + c.more/100
}

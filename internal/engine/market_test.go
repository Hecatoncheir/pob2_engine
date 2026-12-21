package engine

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

func marketRing(id, slot, mods string, price float64) row {
	return row{"id": id, "slot": slot, "price": price, "raw": "Item Class: Rings\nRarity: Rare\nSample\nGold Ring\n--------\n" + mods}
}

func TestMarketAnalyze(t *testing.T) {
	w := newSession(t)
	call(t, w, "equipItem", row{"slot": "Ring 1", "raw": "Редкость: Редкий\nПроба\nКольцо\n--------\n+21 к силе\n+82% к сопротивлению огню"})
	call(t, w, "equipItem", row{"slot": "Helmet", "raw": "Item Class: Helmets\nCap\nStrength: 26"})
	doc, rev := w.doc, w.revision
	result := call(t, w, "analyzeMarket", row{"slots": []string{"Ring 1"}})
	slot := result["slots"].([]any)[0].(row)
	if result["baseline"].(row)["Str"] != 36. || slot["without"].(row)["Str"] != 15. || slot["name"] != "Проба" {
		t.Fatal(slot)
	}
	filters := map[string]any{}
	for _, v := range slot["filters"].([]any) {
		entry := v.(row)
		filters[str(entry, "id")] = entry["min"]
		if str(entry, "label") == "" {
			t.Error("пустая подпись", entry)
		}
	}
	if filters["pseudo.pseudo_total_fire_resistance"] != 75. || filters["pseudo.pseudo_total_strength"] != 11. {
		t.Fatal(filters)
	}
	if w.doc != doc || w.revision != rev {
		t.Fatal("изменена сборка")
	}
	checkStat(t, w, "FireResist", 75)
}

func TestMarketOptimizeCost(t *testing.T) {
	w := newSession(t)
	items := []row{
		marketRing("1", "Ring 1", "+20 to Strength", 0.1),
		marketRing("2", "Ring 1", "+50 to Strength", 0.4),
		marketRing("3", "Ring 2", "+20 to Strength", 0.2),
	}
	args := row{"items": items, "budget": 0.3, "goal": "cost", "targets": row{"Str": 50}, "optimize": true}
	result := call(t, w, "compareMarket", args)
	best, ok := result["best"].(row)
	if !ok || result["truncated"] != false || result["evaluated"] != 4. {
		t.Fatal(result)
	}
	if !slices.Equal(best["ids"].([]any), []any{"1", "3"}) || best["delta"].(row)["Str"] != 40. || math.Abs(best["price"].(float64)-0.3) > 1e-8 {
		t.Fatal(best)
	}
	if best["delta"].(row)["FullDPS"] != nil {
		t.Fatal("несуществующий урон", best)
	}
	args["budget"] = 0.29
	if got := call(t, w, "compareMarket", args); got["best"] != nil {
		t.Fatal("превышение бюджета", got)
	}
	args["targets"] = row{"Str": 10}
	if got := call(t, w, "compareMarket", args)["best"].(row); len(got["ids"].([]any)) != 0 {
		t.Fatal("ненужная покупка", got)
	}
	checkStat(t, w, "Str", 15)
	if w.revision != 1 {
		t.Fatal("изменена ревизия")
	}
}

func TestMarketInvalidAndWarnings(t *testing.T) {
	w := newSession(t)
	call(t, w, "equipItem", marketRing("old", "Ring 1", "+80% to Fire Resistance", 1))
	items := []row{
		marketRing("invalid", "Helmet", "+50 to maximum Life", 1),
		marketRing("lost", "Ring 1", "+60 to maximum Life", 0),
		marketRing("ok", "Ring 2", "+30 to maximum Life\nUnknown line", 0),
	}
	result := call(t, w, "compareMarket", row{"items": items, "goal": "defense", "optimize": true})
	list := result["items"].([]any)
	ok, loss, invalid := list[0].(row), list[1].(row), list[2].(row)
	if ok["id"] != "ok" || ok["eligible"] != true || len(ok["warnings"].([]any)) == 0 || ok["efficiency"] != nil || ok["score"].(float64) <= 0 {
		t.Fatal(ok)
	}
	if loss["eligible"] != false || invalid["error"] == nil || invalid["score"] != nil {
		t.Fatal(list)
	}
	if !slices.Equal(result["best"].(row)["ids"].([]any), []any{"ok"}) {
		t.Fatal(result)
	}
}

func TestMarketAttributes(t *testing.T) {
	w := newSession(t)
	items := []row{marketRing("1", "Ring 1", "+25 to Strength", 1), {"id": "h", "slot": "Helmet", "price": 2, "raw": "Item Class: Helmets\nCap\nStrength: 30\n+10 to Dexterity"}}
	args := row{"items": items, "targets": row{"Dex": 17}, "goal": "cost", "optimize": true}
	got := call(t, w, "compareMarket", args)
	if got["best"] == nil || got["items"].([]any)[1].(row)["error"] == nil {
		t.Fatal(got)
	}
	call(t, w, "equipItem", items[0])
	call(t, w, "equipItem", items[1])
	got = call(t, w, "compareMarket", row{"items": []row{marketRing("2", "Ring 1", "+120 to maximum Life", 1)}})
	if got["items"].([]any)[0].(row)["error"] == nil {
		t.Fatal("не проверены требования старого шлема", got)
	}
}

func TestMarketBound(t *testing.T) {
	w := newSession(t)
	var items []row
	for i := range 50 {
		items = append(items, marketRing(fmt.Sprint(i), fmt.Sprint("Ring ", 1+i%2), fmt.Sprintf("+%d to maximum Life", i+1), 1))
	}
	result := call(t, w, "compareMarket", row{"items": items, "optimize": true, "goal": "defense"})
	if result["truncated"] != true || result["evaluated"] != 200. {
		t.Fatal(result["evaluated"], result["truncated"])
	}
	if result["best"].(row)["delta"].(row)["Life"] != 99. {
		t.Fatal(result["best"])
	}
}

func TestMarketScores(t *testing.T) {
	r := marketReview{before: calculation.Result{Stats: map[string]float64{"FullDPS": 100, "EffectiveHitPool": 200}, Issues: []build.Issue{{Code: "invalid", Message: "ошибка"}}}}
	after := calculation.Result{Stats: map[string]float64{"FullDPS": 110, "EffectiveHitPool": 240}}
	for goal, want := range map[string]float64{"damage": 10, "defense": 20, "balanced": 15, "cost": -2, "issues": 1} {
		r.options.Goal = goal
		v := r.assess(nil, 2, after)
		var efficiency any = want / 2
		if goal == "cost" {
			efficiency = nil
		}
		if !v.eligible() || v.score != want || v.report(goal)["efficiency"] != efficiency {
			t.Fatal(goal, v)
		}
	}
}

func TestMarketValidation(t *testing.T) {
	w := newSession(t)
	v := marketRing("1", "Ring 1", "+10 to maximum Life", 1)
	for _, args := range []row{
		{"items": []row{v, v}}, {"items": []row{v}, "goal": "cost"}, {"items": []row{v}, "budget": -1},
		{"items": []row{v}, "targets": row{"unknown": 5}}, {"items": []row{v}, "goal": "other"}, {"items": make([]row, 51)},
	} {
		if _, err := w.Call(t.Context(), "compareMarket", args); err == nil {
			t.Fatal(args)
		}
	}
	if _, err := w.Call(t.Context(), "analyzeMarket", row{"slots": []string{"Weapon 1 Swap"}}); err == nil {
		t.Fatal("принят неактивный набор")
	}
}

func TestMarketSlotFilters(t *testing.T) {
	w := newSession(t)
	w.Items = []baseItem{{ID: "test", Name: "Gold Ring", RU: "Золотое кольцо", Slots: []string{"Ring 1", "Ring 2"}}}
	call(t, w, "equipItem", row{"slot": "Ring 1", "raw": "Класс предмета: Кольца\nЗолотое кольцо\n+12% к сопротивлению холоду"})
	result := call(t, w, "analyzeMarket", row{"slots": []string{"Flask 1", "Charm 1", "Weapon 1", "Weapon 2", "Ring 1"}})
	slots := result["slots"].([]any)
	for _, detail := range slots[:4] {
		if len(detail.(row)["filters"].([]any)) != 0 {
			t.Fatal(detail)
		}
	}
	if slots[4].(row)["base"] != "Gold Ring" {
		t.Fatal(slots[4])
	}
}

func TestMarketMissingEstimate(t *testing.T) {
	w := newSession(t)
	args := row{"items": []row{marketRing("1", "Ring 1", "+50 to maximum Life", 1)}, "optimize": true, "goal": "damage"}
	result := call(t, w, "compareMarket", args)
	first := result["items"].([]any)[0].(row)
	if first["eligible"] != false || result["best"] != nil || len(first["warnings"].([]any)) == 0 {
		t.Fatal(result)
	}
}

func TestMarketResourceDeficit(t *testing.T) {
	r := marketReview{before: calculation.Result{Stats: map[string]float64{"SpiritReservationDeficit": 0, "FullDPS": 100}}}
	after := calculation.Result{Stats: map[string]float64{"SpiritReservationDeficit": 30, "FullDPS": 120}}
	if v := r.assess(nil, 1, after); v.eligible() || v.score <= 0 || len(v.warnings) == 0 {
		t.Fatal(v)
	}
}

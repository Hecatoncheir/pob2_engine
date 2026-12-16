package engine

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

var ranks = map[string]string{"default": "По условиям сборки", "normal": "Обычный", "magic": "Магический", "rare": "Редкий", "unique": "Уникальный", "mapBoss": "Босс карты", "pinnacle": "Вершинный босс"}

var opponentOptions = sync.OnceValue(func() []row {
	var out []row
	for _, k := range []string{"default", "normal", "magic", "rare", "unique", "mapBoss", "pinnacle"} {
		out = append(out, row{"label": ranks[k], "value": k, "kind": k})
	}
	monsters := clientmeta.Opponents().Monsters
	ids := slices.Sorted(maps.Keys(monsters))
	slices.SortStableFunc(ids, func(a, b string) int { return cmp.Compare(monsters[a].RU, monsters[b].RU) })
	for _, id := range ids {
		m := monsters[id]
		out = append(out, row{"value": id, "kind": m.Kind, "label": m.RU + " · " + ranks[m.Kind], "name": m.Name})
	}
	return out
})

func encounterOptions() []row {
	res := []row{{"value": "none", "label": "Из условий"}}
	for _, k := range slices.Sorted(maps.Keys(clientmeta.Opponents().Resistances)) {
		if k != "None" && !strings.HasPrefix(k, "Minion") {
			res = append(res, row{"value": k, "label": k})
		}
	}
	return []row{
		{"id": "battleScenario", "name": "Сценарий боя", "type": "list", "choices": scenarioChoices},
		{"id": "combatMode", "name": "Состояние персонажа", "type": "list", "choices": []row{
			{"value": "opening", "label": "Начало боя"},
			{"value": "combat", "label": "В процессе боя"},
			{"value": "manual", "label": "Ручная настройка"},
		}},
		{"id": "thresholdMode", "name": "Пороги состояний цели", "type": "list", "choices": []row{
			{"value": "estimate", "label": "Оценивать незаданные пороги"},
			{"value": "manual", "label": "Только ручные значения"},
		}},
		{"id": "enemyProfile", "name": "Противник", "type": "list", "choices": opponentOptions()},
		{"id": "enemyResistanceSet", "name": "Шаблон сопротивлений GGG", "type": "list", "choices": res},
		{"id": "stormOrder", "name": "Приоритет умений молнии", "type": "list", "choices": []row{
			{"value": "rainFirst", "label": "Гроза → сферы → прямые чары"},
			{"value": "orbsFirst", "label": "Сферы → Гроза → прямые чары"},
			{"value": "directFirst", "label": "Прямые чары → Гроза → сферы → прямые чары"},
		}},
	}
}

func opponentKind(id string) string {
	if id == "" {
		return "default"
	}
	if ranks[id] != "" {
		return id
	}
	return clientmeta.Opponents().Monsters[id].Kind
}

func setFlag(m *build.Model, key string, b bool) {
	m.Config[key] = build.ConfigValue{Type: "boolean", Value: strconv.FormatBool(b)}
}

func validateEncounterValues(m build.Model, r *calculation.Result) {
	for _, f := range offenceFields {
		switch f.key {
		case "enemyLife", "enemyFinalLife", "enemyLifeMore", "enemyEnergyShield", "initialShield", "incomingInterval", "pickupDelay", "enemyResistanceVariant":
		default:
			continue
		}
		value, ok := m.Config[f.key]
		if !ok {
			continue
		}
		if _, valid := f.parse(value.Value); !valid {
			missing(r, f.key, "Исправьте значение условия «"+f.name+"».")
			delete(m.Config, f.key)
		}
	}
}

func prepareOpponent(m build.Model, r *calculation.Result) build.Model {
	m.Config = maps.Clone(m.Config)
	if m.Config == nil {
		m.Config = map[string]build.ConfigValue{}
	}
	// Параметры цели нужны до расчёта навыков, в том числе для сборок без активного умения.
	basicConditions(&m, r)
	validateEncounterValues(m, r)
	prepareShield(&m, r)
	if !estimateEnabled(m) && m.Config["thresholdMode"].Value != "manual" {
		missing(r, "thresholdMode", "Укажите способ расчёта порогов состояний.")
	}
	kind := opponentKind(m.Config["enemyProfile"].Value)
	if kind == "" {
		missing(r, "enemyProfile", "Выбранный противник отсутствует в текущем выпуске. Выберите цель заново.")
	} else if kind != "default" {
		setFlag(&m, "enemyUnique", kind == "unique" || kind == "pinnacle" || kind == "mapBoss")
		setFlag(&m, "enemyRare", kind == "rare")
	}
	if level := profileLevel(m); level > 0 {
		r.Stats["EnemyBaseArmour"] = clientmeta.Opponents().Armour[level-1]
		prepareArmour(&m, r)
		applyResistances(&m, r, level)
		applyTargetLife(m, r, level, kind)
		estimateAilments(&m, r, level, kind)
	}
	return m
}

func applyResistances(m *build.Model, r *calculation.Result, level int) {
	id := m.Config["enemyResistanceSet"].Value
	if id == "" || id == "none" {
		return
	}
	curves := clientmeta.Opponents().Resistances[id]
	n := configured(*m, "enemyResistanceVariant", 1)
	if n < 1 || n > float64(len(curves)) || n != float64(int(n)) {
		missing(r, "enemyResistanceSet", "Шаблон или вариант сопротивлений отсутствует в данных клиента.")
		return
	}
	for element, value := range resistanceValues(curves[int(n)-1], level) {
		key := "enemy" + element + "Resist"
		if _, ok := m.Config[key]; ok {
			continue
		}
		m.Config[key] = build.ConfigValue{Type: "number", Value: strconv.Itoa(value)}
	}
	diagnostic(r, "info", "target.resist", "Шаблон сопротивлений выбран вручную. Явные значения стихий имеют приоритет.")
}

func applyTargetLife(m build.Model, r *calculation.Result, level int, kind string) {
	data := clientmeta.Opponents()
	scale := data.Maps[level]
	if kind == "mapBoss" || kind == "pinnacle" {
		scale = data.MapBosses[level]
	}
	life := configured(m, "enemyFinalLife", 0)
	if life > 0 {
		diagnostic(r, "info", "target.life", "Применено итоговое здоровье. Базовое здоровье и поправки карты повторно не учитываются.")
	} else {
		life = configured(m, "enemyLife", 0) * (1 + scale[0]/100) * (1 + configured(m, "enemyLifeMore", 0)/100)
	}
	if life > 0 {
		r.Stats["EnemyLife"] = life
		r.Stats["EnemyEnergyShield"] = configured(m, "enemyEnergyShield", 0)
		r.Stats["EnemyHitPool"] = life + r.Stats["EnemyEnergyShield"]
	} else if configured(m, "enemyEnergyShield", 0) > 0 {
		missing(r, "enemyLife", "Для времени убийства укажите здоровье цели. Щит можно указать отдельно.")
	}
}

func finishOpponent(m build.Model, r *calculation.Result) {
	s := r.Stats
	targetLifeEffects(r)
	if s["EnemyHitPool"] > 0 && s["FullDPS"] > 0 && s["StormTrials"] == 0 {
		s["EstimatedKillSeconds"] = rules.Number("kill_time", s["EnemyHitPool"], s["FullDPS"])
		assumption(r, "target.time", "Время убийства оценено по среднему DPS без фаз и восстановления цели.")
	}
	if s["StormTrials"] == 0 && combatMode(m) == "combat" && s["SharedDefence"] == 0 && s["DefenceHits"] == 0 && m.Config["incomingInterval"].Value != "" {
		warn(r, "rotation.incoming", "Серия входящих попаданий не рассчитана. Проверьте начальные ресурсы и параметры удара.")
	}
	if status := s["StormTrials"]; status > 0 && s["EnemyHitPool"] > 0 {
		assumption(r, "target.time", "Время убийства усредняется только по боям с победой. Для оценки DPS и выживаемости персонажа моделируется всё окно, включая время после гибели цели.")
	}
}

func opponentReport(m build.Model, s map[string]float64) row {
	id := m.Config["enemyProfile"].Value
	kind := opponentKind(id)
	label := ranks[kind]
	if item, ok := clientmeta.Opponents().Monsters[id]; ok {
		label = item.RU
	}
	if label == "" {
		label = "Неизвестный противник"
	}
	return row{"id": id, "name": label, "combatMode": combatMode(m), "estimateThresholds": estimateEnabled(m), "kind": kind, "level": s["EnemyLevel"], "sources": opponentSources(m, s), "settings": "Параметры, которых нет в таблицах GGG, задаются в условиях."}
}

func checkSequence(r *calculation.Result, key, value string) bool {
	if key == "stormOrder" && value != "rainFirst" && value != "orbsFirst" && value != "directFirst" {
		warn(r, "config."+key, fmt.Sprintf("Неизвестная последовательность %q.", value))
		return false
	}
	return true
}

package engine

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/league"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/resistance"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/resource"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

// Меняется при изменении формул Go независимо от версии таблиц клиента.
const formulaVersion = "49"

const gemFormat = 2

var revision = sync.OnceValue(func() string { return formulaRevision(formulaVersion) })

// В редакции 30 заново извлечены коэффициенты той же версии клиента.
// Сохраняем точные отпечатки прежних входов, включая дерево и таблицы действий.
const previousMeta = "ecd1302e711331065384f28c18a4f26fe2e59249b716ea8902d88d80336decba"

func formulaRevision(number string) string {
	base := revisionForMeta(number, clientmeta.SHA256())
	if number == "30" || number == "31" || number == "32" {
		return base
	}
	bolts := league.Hash([]string{base, clientmeta.BoltSHA256()})
	if number == "33" {
		return bolts
	}
	hash := clientmeta.AttributeSHA256()
	switch number {
	case "34", "35", "36", "37", "38":
		hash = "7dad65149844e13e1e43a460e5f43ed3a3305879174ac66b87eafabe9ebf9b1c"
	}
	attributes := league.Hash([]string{bolts, hash})
	switch number {
	case "38":
		// В редакции 39 в utility.json появилась шкала сгустков жизни.
		return league.Hash([]string{attributes, "c6500a9fa7ac66693f176e78fa78496e6da82ac2746b981f9cdb4e3ceeebed92"})
	case "34", "35", "36", "37":
		return attributes
	}
	data := fmt.Sprintf("%x", sha256.Sum256(ascendancyData))
	if number == "39" || number == "40" {
		// До добавления диапазонов здоровья и маны для Каменных кулаков.
		data = "5f69588e56bb6644b29b20605174c92f1f84539c92d18e16f5c0c91f7396bde4"
	}
	return league.Hash([]string{attributes, clientmeta.UtilitySHA256(), native.OracleDigest(), data})
}
func revisionForMeta(number, meta string) string {
	return league.Hash([]string{number, native.TreeDigest(), clientHash, meta, resource.SHA256(), resistance.SHA256(), clientmeta.LightningSHA256(), clientmeta.EncounterSHA256(), clientmeta.ActionSHA256()})
}

// Пересчёт предыдущих формул этого же снимка разрешён только при полном
// совпадении дерева, каталога и исходных таблиц. XML при чтении не меняется.
var sameInputsV8 = sync.OnceValue(func() string {
	return league.Hash([]string{"8", native.TreeDigest(), clientHash, previousMeta, resource.SHA256(), resistance.SHA256()})
})

var sameInputsV9 = sync.OnceValue(func() string {
	return league.Hash([]string{"9", native.TreeDigest(), clientHash, previousMeta, resource.SHA256(), resistance.SHA256(), clientmeta.LightningSHA256()})
})

// В предварительной редакции 10 ещё не было числовых рядов для оценки порогов.
var sameInputsV10 = sync.OnceValue(func() string {
	return league.Hash([]string{"10", native.TreeDigest(), clientHash, previousMeta, resource.SHA256(), resistance.SHA256(), clientmeta.LightningSHA256(), "ce63530ffdebf81394682ef92a597df88a5a327bd6e8dc42015add699b195ee0"})
})

var sameInputsV11 = sync.OnceValue(func() string {
	return league.Hash([]string{"11", native.TreeDigest(), clientHash, previousMeta, resource.SHA256(), resistance.SHA256(), clientmeta.LightningSHA256(), clientmeta.EncounterSHA256()})
})

var sameInputsV12 = sync.OnceValue(func() string {
	return league.Hash([]string{"12", native.TreeDigest(), clientHash, previousMeta, resource.SHA256(), resistance.SHA256(), clientmeta.LightningSHA256(), clientmeta.EncounterSHA256(), "06813f2ec76475627664dc099449e004c0e5823391da9a615bac1ee5f5ab0a5c"})
})

var sameInputsV13 = sync.OnceValue(func() string {
	return league.Hash([]string{"13", native.TreeDigest(), clientHash, previousMeta, resource.SHA256(), resistance.SHA256(), clientmeta.LightningSHA256(), clientmeta.EncounterSHA256(), "25b5f7eb382fe727154bdc932c76b471838c403b8e0d65299ab017c7dd9e35d9"})
})

var sameInputsV14 = sync.OnceValue(func() string {
	return league.Hash([]string{"14", native.TreeDigest(), clientHash, previousMeta, resource.SHA256(), resistance.SHA256(), clientmeta.LightningSHA256(), clientmeta.EncounterSHA256(), "822aa515cba458eb3e6e9f74054e1362f0620e3b3fdd28b1d7db3e022519e546"})
})

var sameInputsV15 = sync.OnceValue(func() string {
	return league.Hash([]string{"15", native.TreeDigest(), clientHash, previousMeta, resource.SHA256(), resistance.SHA256(), clientmeta.LightningSHA256(), clientmeta.EncounterSHA256(), "337d465df59da0f142391636e267646bbe9427c26ad2e09f11cbed57da082ae2"})
})

func sameSource(rev string) bool {
	if clientmeta.SHA256() != "a01fc9703ee403807d0f86f4c8fcc9d43628ab5874ca09b987351b2b1570bc2b" {
		return false
	}
	for _, number := range []string{"30", "31", "32", "33", "34", "35", "36", "37", "38", "39", "40", "41", "42", "43", "44"} {
		if rev == formulaRevision(number) {
			return true
		}
	}
	// Редакции со снимком 27353744 и теми же таблицами действий.
	for _, number := range []string{"16", "17", "18", "19", "20", "21", "22", "23", "24", "25", "26", "27", "28", "29"} {
		if rev == revisionForMeta(number, previousMeta) {
			return true
		}
	}
	for _, previous := range []func() string{sameInputsV8, sameInputsV9, sameInputsV10, sameInputsV11, sameInputsV12, sameInputsV13, sameInputsV14, sameInputsV15} {
		if rev == previous() {
			return true
		}
	}
	return false
}

func checkVersion(d *build.Document, tree, wantTree, wantRevision string) error {
	compatible := (wantRevision == revision() || sameSource(wantRevision)) && sameSource(d.DataRevision())
	if tree != wantTree || (d.DataRevision() != "" && d.DataRevision() != wantRevision && !compatible) {
		return fmt.Errorf("данные сборки (дерево %s) не совпадают с выбранным выпуском %s. Используйте «Смена лиги» для проверки копии", tree, wantTree)
	}
	return nil
}

func (c *Calculator) LeagueCatalog() (league.Catalog, error) {
	out, err := native.LeagueTree(false)
	if err != nil {
		return out, err
	}
	if len(c.Gems) == 0 || len(c.Items) == 0 {
		return out, fmt.Errorf("для сравнения нужен проверенный client-data.json из комплекта движка")
	}
	out.Version = LeagueVersion()
	out.Rules = leagueRules()
	err = c.catalogEntries(&out)
	return out, err
}

func (c *Calculator) catalogEntries(out *league.Catalog) error {
	out.Gems = league.Entries{}
	for _, g := range c.Gems {
		if g.ID == "" || out.Gems[g.ID].Kind != "" {
			return fmt.Errorf("неоднозначный ID камня %q", g.ID)
		}
		out.Gems[g.ID] = gemRecord(g)
	}
	out.Items = league.Entries{}
	for _, item := range c.Items {
		if item.ID == "" || out.Items[item.ID].Effects != "" {
			return fmt.Errorf("неоднозначный ID базы %q", item.ID)
		}
		out.Items[item.ID] = league.Entry{Name: item.Name, Effects: league.Hash(item), Details: itemDetails(item)}
	}
	return nil
}

func itemDetails(item baseItem) []string {
	lines := []string{item.RU, strings.Join(item.Slots, ", ")}
	if req := item.Requires; req != [3]int{} {
		lines = append(lines, fmt.Sprintf("Требования — %d силы, %d ловкости, %d интеллекта", req[0], req[1], req[2]))
	}
	if d := item.Defence; d != [3]float64{} {
		lines = append(lines, fmt.Sprintf("Броня %g, уклонение %g, энергетический щит %g", d[0], d[1], d[2]))
	}
	if item.Block > 0 {
		lines = append(lines, fmt.Sprintf("Базовый шанс блока %g%%", item.Block))
	}
	if item.ReloadMS > 0 {
		lines = append(lines, fmt.Sprintf("Базовое время перезарядки — %g мс", item.ReloadMS))
	}
	if w := item.Weapon; w[2] > 0 {
		lines = append(lines, fmt.Sprintf("Физический урон %d–%d, время атаки %d мс, шанс крита %g%%", w[0], w[1], w[2], float64(w[3])/100))
	}
	return lines
}

func gemRecord(g gem) league.Entry {
	e := league.Entry{Format: gemFormat, Name: g.Name, Kind: "skill", Levels: g.Levels, Parts: map[int]string{1: g.ID}}
	if g.Support {
		e.Kind = "support"
	}
	for i, a := range clientmeta.Attacks(g.ID) {
		e.Parts[i+1] = a.Effect
	}
	for i, v := range clientmeta.Variants(g.ID) {
		e.Parts[i] = v.Effect
	}
	e.Description = gemDescriptionLines(g)
	if g.RU != "" {
		e.Details = []string{g.RU}
	}
	e.Effects = league.Hash([]any{g, clientmeta.SkillParameters(g.ID), resource.Skill(g.ID), resource.Reservations(g.ID), clientmeta.Actions(g.ID)})
	return e
}

type Baseline struct {
	Issues  *LeagueIssues      `json:"issues,omitempty"`
	Stages  []StageEstimate    `json:"stages,omitempty"`
	Catalog league.Catalog     `json:"catalog"`
	XML     string             `json:"xml,omitempty"`
	Stats   map[string]float64 `json:"stats,omitempty"`
	Items   map[int]string     `json:"items,omitempty"`
}

type Snapshot struct {
	Schema   int      `json:"schema"`
	Digest   string   `json:"digest"`
	Baseline Baseline `json:"baseline"`
}

func (c *Calculator) LeagueSnapshot(ctx context.Context, xml []byte) (Snapshot, error) {
	cat, err := c.LeagueCatalog()
	if err != nil {
		return Snapshot{}, err
	}
	b := Baseline{Catalog: cat}
	if len(xml) > 0 {
		if err = b.attach(ctx, c, xml); err != nil {
			return Snapshot{}, err
		}
	}
	return Snapshot{Schema: 1, Digest: league.Hash(b), Baseline: b}, nil
}

func (b *Baseline) attach(ctx context.Context, c *Calculator, xml []byte) error {
	doc, err := build.Parse(xml)
	if err != nil {
		return err
	}
	r, err := c.Calculate(ctx, doc)
	if err != nil {
		return err
	}
	b.Stats, b.XML = r.Stats, string(xml)
	b.Issues = leagueIssues(r.Issues)
	m, _ := doc.Model()
	b.Items = map[int]string{}
	for _, it := range m.Items {
		b.Items[it.ID] = c.parseItem(it.Raw).baseID
	}
	return doc.VisitLeagueStages(func(model build.Model) error {
		result, err := c.estimateStage(ctx, model)
		if err == nil {
			b.Stages = append(b.Stages, result)
		}
		return err
	})
}

func ReadLeagueSnapshot(raw []byte) (Baseline, error) {
	var s Snapshot
	if err := json.Unmarshal(raw, &s); err != nil {
		return Baseline{}, fmt.Errorf("не удалось прочитать снимок лиги: %w", err)
	}
	c := s.Baseline.Catalog
	if s.Schema != 1 || s.Digest != league.Hash(s.Baseline) || c.Version.Client == "" || c.Version.Tree == "" || len(c.Nodes) == 0 || len(c.Gems) == 0 || len(c.Items) == 0 {
		return Baseline{}, fmt.Errorf("повреждённый или несовместимый снимок лиги")
	}
	if c.Version.Revision == "" {
		return Baseline{}, fmt.Errorf("в снимке нет редакции данных GGG")
	}
	for _, gem := range c.Gems {
		if gem.Format != gemFormat {
			return Baseline{}, fmt.Errorf("формат камней в снимке не поддерживается. Выберите снимок текущего формата")
		}
	}
	_, err := c.Positions()
	return s.Baseline, err
}

func PreviousTree() (Baseline, error) {
	tree, err := native.LeagueTree(true)
	tree.Version.League = "Forbidden Rites"
	return Baseline{Catalog: tree}, err
}

func gemDescriptionLines(g gem) []string {
	var lines []string
	if g.DescriptionRu != "" {
		lines = append(lines, g.DescriptionRu)
	}
	if rule, ok := clientmeta.SupportFor(g.ID); ok && (rule.Costs[1] != 100 || len(rule.Effects) > 0) {
		lines = append(lines, supportLines(g.ID, 1)...)
	}
	if time := clientmeta.CastSeconds(g.ID); time > 0 {
		lines = append(lines, fmt.Sprintf("Время применения %g с", time))
	}
	for _, lvl := range g.Levels {
		if line := gemLevelLine(g, lvl); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func gemLevelLine(g gem, lvl int) string {
	info := clientmeta.Level(g.ID, lvl)
	if info.Mana < 0 && len(g.Damage[lvl]) == 0 {
		return ""
	}
	parts := []string{fmt.Sprintf("Ур. %d", lvl)}
	if info.Mana >= 0 {
		parts = append(parts, fmt.Sprintf("мана %d", info.Mana))
	}
	if damage := g.Damage[lvl]; len(damage) == 3 {
		parts = append(parts, fmt.Sprintf("%v %v–%v", damage[0], damage[1], damage[2]))
	}
	if info.Cooldown > 0 {
		parts = append(parts, fmt.Sprintf("перезарядка %g с", info.Cooldown))
	}
	parts = append(parts, ongoingLines(g.ID, lvl)...)
	parts = append(parts, attackDescriptions(g.ID, lvl)...)
	return strings.Join(parts, " · ")
}

func LeagueVersion() league.Version {
	return league.Version{Rules: rules.Active().Digest(), League: clientmeta.League(), Tree: native.CurrentVersion(), Client: clientmeta.ClientBuild(), Revision: revision()}
}

func attackDescriptions(id string, level int) []string {
	var result []string
	attackDetails(func(text string) { result = append(result, text) }, id, level)
	return result
}

func characterRateRule() league.Entry {
	c := clientmeta.Rates()
	return league.Entry{Name: "Регенерация, перезарядка щита и меткость", Effects: league.Hash(c), Details: []string{
		fmt.Sprintf("Регенерация маны %g%% максимума за минуту", c.ManaPerMinutePct),
		fmt.Sprintf("Перезарядка щита %g%% за минуту, задержка %g с", c.ShieldPerMinutePct, c.ShieldDelaySeconds),
		fmt.Sprintf("Меткость +%g за уровень, +%g за единицу ловкости", c.AccuracyPerLevel, c.AccuracyPerDexterity),
	}}
}

func leagueRules() league.Entries {
	pools, poolLines := resource.LeagueParameters()
	res, resLines := resistance.LeagueParameters()
	crit, evasion := clientmeta.CritBonus(), clientmeta.Evasion()
	trials, perTrial := clientmeta.Trials(), clientmeta.PerTrial()
	entries := league.Entries{
		"resources":      {Name: "Ресурсы и резерв", Effects: resource.SHA256(), Parameters: pools, Details: poolLines},
		"resistances":    {Name: "Сопротивления и штрафы", Effects: resistance.SHA256(), Parameters: res, Details: resLines},
		"characterRates": characterRateRule(),
		"recoveryRules":  {Name: "Похищение и заряды", Effects: league.Hash(clientmeta.Recovery())},
		"summonRules":    {Name: "Уровни и атаки приспешников", Effects: league.Hash(clientmeta.Summons())},
		"ailments":       {Name: "Параметры состояний и истощения", Effects: league.Hash(clientmeta.Ailments())},
		"hitDefence":     {Name: "Предел блока и урон хаосом по щиту", Effects: league.Hash(clientmeta.Defence())},
		"combatRatings":  {Name: "Рейтинги противника, защита и дистанция", Effects: league.Hash(clientmeta.Combat())},
		"combat":         {Name: "Критический урон и уклонение", Effects: league.Hash([]float64{crit, evasion}), Details: []string{fmt.Sprintf("Бонус критического удара %g%%, базовое уклонение %g", crit, evasion)}},
		"trials":         {Name: "Очки восхождения", Effects: league.Hash([]int{trials, perTrial}), Details: []string{fmt.Sprintf("Испытаний %d, очков за испытание %d", trials, perTrial)}},
		"hazards":        {Name: "Параметры ловушек и состояний", Effects: league.Hash(clientmeta.Hazards())},
		"encounters":     {Name: "Противники и опорные значения порогов", Effects: clientmeta.EncounterSHA256()},
		"formulas":       {Name: "Формулы движка", Effects: formulaVersion, Details: []string{"Версия " + formulaVersion}},
	}
	addRuleEntries(entries, rules.Active())
	return entries
}

// Формулы сравниваются и по выражению, и по вызываемым правилам.
// Старый отпечаток сохраняется для снимков без отдельных параметров.
func addRuleEntries(entries league.Entries, p *rules.Package) {
	bindings, events := p.Connections()
	entries["yaml"] = league.Entry{Name: "Привязки свойств и события YAML", Effects: p.Digest(), Parameters: league.Hash([]any{bindings, events}), Details: []string{fmt.Sprintf("Привязок %d, событий %d", len(bindings), len(events))}}
	definitions := map[string]rules.Rule{}
	for _, rule := range p.Definitions() {
		definitions[rule.ID] = rule
	}
	computed := map[string]string{}
	var digest func(string) string
	digest = func(id string) string {
		if h, ok := computed[id]; ok {
			return h
		}
		rule := definitions[id]
		deps := map[string]string{}
		for _, dep := range p.Dependencies(id) {
			deps[dep] = digest(dep)
		}
		computed[id] = league.Hash([]any{rule.Inputs, rule.When, rule.Formula, rule.Unit, deps})
		return computed[id]
	}
	for _, rule := range p.Definitions() {
		lines := []string{rule.Formula, rule.Unit}
		if rule.When != "" {
			lines = append(lines, "Условие · "+rule.When)
		}
		if deps := p.Dependencies(rule.ID); len(deps) > 0 {
			lines = append(lines, "Зависимости · "+strings.Join(deps, ", "))
		}
		entries["yaml."+rule.ID] = league.Entry{Name: rule.Name, Effects: league.Hash(rule), Parameters: digest(rule.ID), Details: lines}
	}
}

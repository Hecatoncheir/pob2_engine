package engine

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/league"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/resistance"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/resource"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
	"github.com/Hecatoncheir/pob2_engine/internal/gamedata"
)

// Меняется при изменении формул Go независимо от версии таблиц клиента.
const formulaVersion = "112"

// До редакции 107 в дерево не входили условия открытия из QuestFlags.
const treeBeforeQuests = "60008adfb24da1fbf931c0a4867f7e6aa1055ddafa6dbbdab0f31ddb7a82d365"

const gemFormat = 2

var revision = sync.OnceValue(func() string { return formulaRevision(formulaVersion) })

// В редакции 30 заново извлечены коэффициенты той же версии клиента.
// Сохраняем точные отпечатки прежних входов, включая дерево и таблицы действий.
const previousMeta = "ecd1302e711331065384f28c18a4f26fe2e59249b716ea8902d88d80336decba"

func formulaRevision(number string) string {
	if digest, ok := client27398086[number]; ok {
		return digest
	}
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
	return actionRevision(number, attributes)
}

func actionRevision(number, attributes string) string {
	data := fmt.Sprintf("%x", sha256.Sum256(ascendancyData))
	if number == "39" || number == "40" {
		// До добавления диапазонов здоровья и маны для Каменных кулаков.
		data = "5f69588e56bb6644b29b20605174c92f1f84539c92d18e16f5c0c91f7396bde4"
	}
	edition, _ := strconv.Atoi(number)
	oracle := native.OracleDigest()
	if edition <= 107 {
		oracle = "2d4b91fd8dfc0ffc27d3e2366144a23937be4e2b6ac969fd6d974aabbe5c3f62"
	}
	hashes := []string{attributes, clientmeta.UtilitySHA256(), oracle, data}
	hashes = append(hashes, gemDigests(edition)...)
	if edition >= 82 {
		hashes = append(hashes, ragingDigest(edition))
	}
	if edition >= 54 {
		hashes = append(hashes, clientmeta.PoiseSHA256())
	}
	if edition >= 66 {
		hashes = append(hashes, clientmeta.ManifestSHA256())
	}
	if edition >= 57 {
		digest := companionDigest(edition)
		hashes = append(hashes, digest)
	}
	if edition >= 56 {
		// В редакции 61 добавлено время самостоятельных действий.
		timing := clientmeta.ChainTimeSHA256()
		if edition <= 60 {
			timing = "4a52f73fe87223a67cc34437340a6e53b7611a870a413849216ae17d08470320"
		} else if edition == 61 {
			timing = "85ae2ca1b53d08d4d7bf43ec1ff004704c450272c4dffc994fc1b849d3fc218a"
		}
		hashes = append(hashes, timing)
	}
	return league.Hash(hashes)
}

func gemDigests(edition int) []string {
	var hashes []string
	if edition == 105 {
		// В первой редакции списка исключены только кровотечение и отравление.
		hashes = append(hashes, "53d8cbb2895dc7b675e2ad340656ac76f6c7136dafae80e47669146158bb9be5")
	} else if edition > 105 {
		hashes = append(hashes, gamedata.AvailabilityDigest())
	}
	if edition >= 104 {
		hashes = append(hashes, clientmeta.UndeadSHA256())
	}
	if edition >= 103 {
		hashes = append(hashes, clientmeta.MinionSupportSHA256())
	}
	return hashes
}

func ragingDigest(edition int) string {
	if edition < 88 {
		// До извлечения скорости движения и дистанции атаки неистового духа.
		return "3ba429ff13581da5a87bf2ed36482b58fbf27ea93a0aaf3c8cc1867bc9e47f7b"
	}
	return clientmeta.RagingSHA256()
}

func companionDigest(edition int) string {
	if edition > 96 {
		return clientmeta.CompanionSHA256()
	}
	// До добавления профилей стай.
	digest := "939c264f27552d0f04a410551a04f73048c5db152cbf30ba2b52d519c16ca92c"
	if edition <= 72 {
		// До выделения команд джиннов и оруженосца.
		digest = "91ce44b802b755f1fc62f2857f1bdc717a90c470acf86a684c99a8cdbca59c86"
	}
	return digest
}

func revisionForMeta(number, meta string) string {
	tree := treeBeforeQuests
	catalog := catalogThrough107
	if n, _ := strconv.Atoi(number); n >= 108 {
		catalog = clientHash
	} else if meta == clientmeta.SHA256() {
		meta = "3116d5ebcb6fa8ae86a66fdac55af4ad6e249cf09502d9769d1006b480493fc3"
	}
	if number == "107" {
		tree = "bb269e937767f9a3fcf8cd99d3405bafe6cf6f7cab78bb3e057ab7a66c185e14"
	}
	if n, _ := strconv.Atoi(number); n >= 108 {
		tree = native.TreeDigest()
	}
	return league.Hash([]string{number, tree, catalog, meta, resource.SHA256(), resistance.SHA256(), clientmeta.LightningSHA256(), clientmeta.EncounterSHA256(), clientmeta.ActionSHA256()})
}

// Пересчёт предыдущих формул этого же снимка разрешён только при полном
// совпадении дерева, каталога и исходных таблиц. XML при чтении не меняется.
var sameInputsV8 = sync.OnceValue(func() string {
	return league.Hash([]string{"8", treeBeforeQuests, catalogThrough107, previousMeta, resource.SHA256(), resistance.SHA256()})
})

var sameInputsV9 = sync.OnceValue(func() string {
	return league.Hash([]string{"9", treeBeforeQuests, catalogThrough107, previousMeta, resource.SHA256(), resistance.SHA256(), clientmeta.LightningSHA256()})
})

// В предварительной редакции 10 ещё не было числовых рядов для оценки порогов.
var sameInputsV10 = sync.OnceValue(func() string {
	return league.Hash([]string{"10", treeBeforeQuests, catalogThrough107, previousMeta, resource.SHA256(), resistance.SHA256(), clientmeta.LightningSHA256(), "ce63530ffdebf81394682ef92a597df88a5a327bd6e8dc42015add699b195ee0"})
})

var sameInputsV11 = sync.OnceValue(func() string {
	return league.Hash([]string{"11", treeBeforeQuests, catalogThrough107, previousMeta, resource.SHA256(), resistance.SHA256(), clientmeta.LightningSHA256(), clientmeta.EncounterSHA256()})
})

var sameInputsV12 = sync.OnceValue(func() string {
	return league.Hash([]string{"12", treeBeforeQuests, catalogThrough107, previousMeta, resource.SHA256(), resistance.SHA256(), clientmeta.LightningSHA256(), clientmeta.EncounterSHA256(), "06813f2ec76475627664dc099449e004c0e5823391da9a615bac1ee5f5ab0a5c"})
})

var sameInputsV13 = sync.OnceValue(func() string {
	return league.Hash([]string{"13", treeBeforeQuests, catalogThrough107, previousMeta, resource.SHA256(), resistance.SHA256(), clientmeta.LightningSHA256(), clientmeta.EncounterSHA256(), "25b5f7eb382fe727154bdc932c76b471838c403b8e0d65299ab017c7dd9e35d9"})
})

var sameInputsV14 = sync.OnceValue(func() string {
	return league.Hash([]string{"14", treeBeforeQuests, catalogThrough107, previousMeta, resource.SHA256(), resistance.SHA256(), clientmeta.LightningSHA256(), clientmeta.EncounterSHA256(), "822aa515cba458eb3e6e9f74054e1362f0620e3b3fdd28b1d7db3e022519e546"})
})

var sameInputsV15 = sync.OnceValue(func() string {
	return league.Hash([]string{"15", treeBeforeQuests, catalogThrough107, previousMeta, resource.SHA256(), resistance.SHA256(), clientmeta.LightningSHA256(), clientmeta.EncounterSHA256(), "337d465df59da0f142391636e267646bbe9427c26ad2e09f11cbed57da082ae2"})
})

func sameSource(rev string) bool {
	if clientmeta.SHA256() != "ad1ef8d129f8276b1929fae84231451446f7549097583109e648c002c5134017" {
		return false
	}
	for _, number := range []string{"30", "31", "32", "33", "34", "35", "36", "37", "38", "39", "40", "41", "42", "43", "44"} {
		if rev == formulaRevision(number) {
			return true
		}
	}
	// Редакции с текущим снимком и теми же таблицами действий.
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

// Переход на проверенный снимок той же лиги после сопоставления каталогов.
// В исходном XML сохраняется редакция, с которой создан документ.
func previousSnapshot(rev string) bool {
	if clientmeta.ClientBuild() != "27491293" || native.CurrentVersion() != "1.0.0" {
		return false
	}
	current, _ := strconv.Atoi(formulaVersion)
	for number := 50; number < current; number++ {
		if rev == formulaRevision(strconv.Itoa(number)) {
			return true
		}
	}
	return previousInputs[rev]
}

// Отпечатки формул 8–49 рассчитаны версией 6.0.0 на исходных таблицах 27353744.
var previousInputs = map[string]bool{
	"c93ac6c55f6fb55ba1a816e714066eab5e59c4962a87a65521774ccaf76e82c0": true, // 8
	"1cee0d7a2cb6f4e856eaa306f0f11d18200a608a88f337146a91b67c19398e13": true, // 9
	"cbfd533a788dfec458b4c101a776c735faaf16c77109c1f0fd2322e0cb9acd96": true, // 10
	"d05010f5f4b84a767b5ce11a289d004669d95ddfa9ccf061f87291335391236e": true, // 11
	"95425528cef7cc68911cc00eddf3929494b539264e3fa4bb3b70772a4a7c98cf": true, // 12
	"ab50eb81352f790de69e0723781623639d88e146ee899f6a0854357a462d5cd6": true, // 13
	"1561a6c3e5e9bf9fafc4763971cd2a5bd00bf2cc5f72e3637f024da8ec343ac5": true, // 14
	"a09a861c8d632c301c1804c17d0db6170bd72e028abd2485814fc26e69296ef1": true, // 15
	"3ea047d82311d1a6d34b706786fa1554fac1a51e6215fd5ef8d517f596e0a4bf": true, // 16
	"2229ca12ba9549a237e5de93698ac9052786054fa1a8f18c6f12a6bb18090d82": true, // 17
	"c5b83920e637a3dacb68fc1893ca9e9660e4322aee941dc1be3ca76462e56fb5": true, // 18
	"2dea4f7e85309996ca50f4bac38793b60440fd40c02ddb766fae251e9ce82b3d": true, // 19
	"4658c1cba9fa2e5baec513872f0883eb5c0d9514fa875b3aeed5986d10f39f1b": true, // 20
	"3b0bb10b58567b100802bf8b5963e53d6ee88a88a118e53874b74543cb662fd1": true, // 21
	"cfcb259df3f38e82ee8add422a520ecb8e34dba12702290f52dad4bc065ff8db": true, // 22
	"4d9b6c3cfba1bf5a70d3a73f1d975e501f584c384bcc9a22161ea2187d65b2b8": true, // 23
	"741572aedabbb7dba314abe00f60cac0792499f9da769405a97e553de61ebb83": true, // 24
	"e61767ecb5367b590bea87b2e8b44032720a0c232ade98448104259e6e4f8db6": true, // 25
	"58308c15c713b41b027c0828725507d82637e7e0885abaaf7f40f2d9c0f8c64a": true, // 26
	"029e6753dee4247a2c07fedf5fdb4ec128d553871d5b50867393095822f558fb": true, // 27
	"cd4a765c6c113dbb711ed906e997802fb54287fca015f4db3d1904ea223f8019": true, // 28
	"159612de0efd139292300cf374677375f319462cabf85bf39d3db1781b4791f5": true, // 29
	"79d283f30902070f5d716dd403d5babcda051f09c1bf9b1a8ddfa18de350caa8": true, // 30
	"08d261c648180f99eb97139e532866f777e7d533a4f828141662d28bdcb5095c": true, // 31
	"d30f75915e6edf86fb6f5549c5887d37de4177a8b3f0cb584e95d75f630f17b0": true, // 32
	"57f30245edfa84549120b6f83d8c929972e61aa4cf77b7de8de0ffffa02170e9": true, // 33
	"dfba39062dd6910ddf2e6b5265f4b75fe0e67937596ce12d6c76ccd230402a83": true, // 34
	"c2bd978228bee996ac5bc68cfe57824e5a1e102d21d891ff98d8568aa1442b9d": true, // 35
	"2754657ca0f5d6440f4964e36efdd218089f44e46f66879fc240bb09730e8f61": true, // 36
	"8cc1a5be25e6aaee71688834bb6a3242f9bdc7123d33b602be6cff26f8614a2c": true, // 37
	"96a3012dd59c43f04b84a3bea10273f3a42a3b0185cebb1ccf1a1b67d83a259f": true, // 38
	"36c9d4f2110b07410fd0fe58f453bdd284c7f5113c0f2e3178568f490cf8139f": true, // 39
	"bb80b5a85ea9c72be8d46f738077a9732955c705d05a26a75f3c6f45ab7261cb": true, // 40
	"b1768a6a3209ed15beedd452b8312dff27f8943d82a081688c3bf86e60efda74": true, // 41
	"145c355762f1b8a2e7616bb68870b3363ce9cfb3b7f62189730ce6fa5f35184b": true, // 42
	"69c0f26eb5ccdd5311caf270b279ac69f1fdd55664ba80a91e462b1bcee315f3": true, // 43
	"cc3b9236df4f44016c6050f293e4790489ac11aa003f957fc72a57c9307574c0": true, // 44
	"460d6f56c8cc83435e2ea4135c62f666e6223a00f071b56c112dda4306b3ba76": true, // 45
	"1c55f5cc73b79ff32e057141aa3a2b752b3b12dd56cbe7cf66a20705ae3f8113": true, // 46
	"6cc03bd1ff34258b6bfceb48914827a162e4445d846ef836de4bf9ed73ffa705": true, // 47
	"423812bde456ac1119ec5208c8fc9aaaf0e88346de546fba799ef50f8c7270d5": true, // 48
	"20960e4bdadf53ed217471a73dc910a464bab24895424724da2f55bd8c9d3c33": true, // 49

}

func checkVersion(d *build.Document, tree, wantTree, wantRevision string) error {
	compatible := (wantRevision == revision() || sameSource(wantRevision)) && sameSource(d.DataRevision())
	compatible = compatible || wantRevision == revision() && previousSnapshot(d.DataRevision())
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
	if item.RunicWard > 0 {
		lines = append(lines, fmt.Sprintf("Рунический барьер %g", item.RunicWard))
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
	if rule, ok := clientmeta.SupportFor(g.ID); ok && (rule.Costs[1] != 100 || len(rule.Effects) > 0 || mappedSupport(g.ID)) {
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
		"encounters":     {Name: "Противники и опорные значения порогов", Effects: league.Hash([]string{clientmeta.EncounterSHA256(), clientmeta.PoiseSHA256()})},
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

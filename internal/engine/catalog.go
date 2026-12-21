// Package engine связывает мастерскую с локальными данными клиента и деревом GGG.
package engine

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/resistance"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/resource"
	"github.com/Hecatoncheir/pob2_engine/internal/gamedata"
)

const source = "ggg-native"

var dataID = "ggg-" + native.CurrentVersion()

const catalogThrough107 = "1be08b9d766b89b5a65bc0fa9c3c6ee7dc9b5a535347264d621562d20e4ab0cf"
const clientHash = "e9e67d58104c08530f6c5e7fb737e8a1ebbe40d6f17bff48d1ff5d451ebde1a2"

type row = map[string]any
type gem struct {
	ID, Name, RU               string
	Description, DescriptionRu string
	Support                    bool
	Levels                     []int
	CastSpeed                  float64
	Damage                     map[int][]any
}
type baseItem struct {
	clientmeta.Item
	Name, RU string
	Slots    []string
	Defence  [3]float64
}
type clientData struct {
	Gems  []gem
	Items []baseItem
}
type Calculator struct {
	unavailable   map[string]bool
	preparedItems map[string]equipment
	clientData
	classes []native.Class
	data    *gamedata.Dataset
	hash    string
	rules   map[string]clientmeta.Support
	sockets map[int]bool
}

func readClient() (clientData, error) {
	var data clientData
	file := os.Getenv("POB2_GAME_DATA")
	required := file != ""
	if !required {
		exe, err := os.Executable()
		if err != nil {
			return data, err
		}
		file = filepath.Join(filepath.Dir(exe), "client-data.json")
	}
	b, err := os.ReadFile(file)
	if !required && errors.Is(err, os.ErrNotExist) {
		return data, nil
	}
	if err != nil {
		return data, fmt.Errorf("не удалось открыть справочник клиента %s, проверьте client-data.json: %w", clientmeta.ClientBuild(), err)
	}
	// Каталоги отличаются только переводами условных пассивных умений.
	if hash := fmt.Sprintf("%x", sha256.Sum256(b)); hash != clientHash && hash != catalogThrough107 {
		return data, fmt.Errorf("неизвестная версия client-data.json, ожидается снимок %s", clientmeta.ClientBuild())
	}
	if err = json.Unmarshal(b, &data); err != nil {
		return data, err
	}
	items, err := clientmeta.Items(clientHash, len(data.Items))
	if err != nil {
		return data, err
	}
	for i, item := range items {
		data.Items[i].Item = item
	}
	data.Items = append(data.Items, flaskBases()...)
	return data, nil
}

var New = sync.OnceValues(load)

func load() (*Calculator, error) {
	if resource.ClientBuild() != clientmeta.ClientBuild() || resistance.ClientBuild() != clientmeta.ClientBuild() {
		return nil, fmt.Errorf("ресурсы, сопротивления и камни взяты из разных выпусков клиента")
	}
	data, err := readClient()
	if err != nil {
		return nil, err
	}
	classes, err := native.Classes()
	if err != nil {
		return nil, err
	}
	c := &Calculator{unavailable: unavailableGems(data.Gems), rules: clientmeta.Supports(), sockets: map[int]bool{}, clientData: data, classes: classes}
	inputs := revision() + native.SourceSHA256 + rules.Active().Digest()
	if len(data.Gems) > 0 {
		inputs += clientHash
	}
	c.hash = fmt.Sprintf("%x", sha256.Sum256([]byte(inputs)))
	catalog := gamedata.RuntimeCatalog{TreeVersion: native.CurrentVersion()}
	for _, v := range classes {
		catalog.Classes = append(catalog.Classes, gamedata.Class{ID: v.ID, Name: v.Name, StartNode: v.Start, Strength: int(v.Strength), Dexterity: int(v.Dexterity), Intelligence: int(v.Intelligence)})
	}
	positions, err := native.CatalogPositions()
	if err != nil {
		return nil, err
	}
	for _, p := range positions {
		if p.Kind == "Socket" {
			c.sockets[p.ID] = true
		}
		catalog.Nodes = append(catalog.Nodes, gamedata.Node{ID: p.ID, Name: p.Name, Neighbors: p.Edges, Stats: p.Lines, AttributeChoice: p.Choice})
	}
	c.addClientData(&catalog)
	c.data, err = gamedata.NewRuntimeCatalog(catalog, dataID, c.hash, "")
	return c, err
}

func (c *Calculator) addClientData(catalog *gamedata.RuntimeCatalog) {
	for _, v := range c.Gems {
		catalog.Gems = append(catalog.Gems, v.entry())
	}
	for _, v := range c.Items {
		catalog.Items = append(catalog.Items, gamedata.Item{Name: v.Name, Slots: v.Slots, SlotType: v.Slots[0]})
	}

}

func (g gem) entry() gamedata.Gem {
	e := gamedata.Gem{ID: g.ID, GameID: g.ID, VariantID: g.ID, SkillID: g.ID, Name: g.Name, Support: g.Support}
	for _, l := range g.Levels {
		e.Levels = append(e.Levels, gamedata.GemLevel{Level: l})
	}
	// Качество хранится в документе. Эффекты читаются из clientmeta при расчёте.
	for i := 0; i <= 100; i++ {
		e.Qualities = append(e.Qualities, i)
	}
	return e
}

func (c *Calculator) CatalogData(ctx context.Context) (*gamedata.Dataset, error) {
	return c.data, ctx.Err()
}
func (c *Calculator) class(id int) (native.Class, error) {
	for _, v := range c.classes {
		if v.ID == id {
			return v, nil
		}
	}
	return native.Class{}, fmt.Errorf("неизвестный класс GGG %d", id)
}
func (c *Calculator) OriginalCatalog(ctx context.Context, kind, query string, offset, limit int) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows := c.entries(kind)
	query = strings.ToLower(strings.TrimSpace(query))
	if query != "" {
		rows = slices.DeleteFunc(rows, func(v row) bool {
			return !strings.Contains(strings.ToLower(fmt.Sprint(v["id"], " ", v["name"], " ", v["ru"])), query)
		})
	}
	if limit <= 0 {
		limit = 100
	}
	offset = min(max(0, offset), len(rows))
	return json.Marshal(row{"source": source, "kind": kind, "entries": rows[offset : offset+min(limit, len(rows)-offset)], "total": len(rows), "offset": offset, "limit": limit, "client": len(c.Gems) > 0})
}

func (c *Calculator) entries(kind string) []row {
	out := []row{}
	switch kind {
	case "config":
		return conditions()
	case "slots":
		for _, slot := range slots {
			out = append(out, row{"id": slot, "name": slot})
		}
	case "classes":
		return c.classEntries()
	case "nodes", "passives":
		return c.nodeEntries()
	case "gems", "supports", "skills":
		return c.gemEntries(kind)
	case "items", "bases":
		for _, v := range c.Items {
			if !hiddenName(v.Name, v.RU) {
				out = append(out, v.entry())
			}
		}
	}
	return out
}

func hiddenName(name, ru string) bool {
	return strings.Contains(strings.ToUpper(name+" "+ru), "[DNT")
}

func (v baseItem) entry() row {
	r := row{"id": v.ID, "name": v.Name, "ru": v.RU, "type": v.Slots[0], "slots": v.Slots, "armour": v.Defence[0], "evasion": v.Defence[1], "energyShield": v.Defence[2], "requirements": v.Requires}
	if v.RunicWard > 0 {
		r["runicWard"] = v.RunicWard
	}
	if v.Block > 0 {
		r["block"] = v.Block
	}
	if v.Weapon[2] > 0 {
		r["physicalMin"], r["physicalMax"] = v.Weapon[0], v.Weapon[1]
		r["attacksPerSecond"] = 1000 / float64(v.Weapon[2])
		r["critChance"] = float64(v.Weapon[3]) / 100
	}
	return r
}

func (c *Calculator) classEntries() []row {
	out := []row{}
	for _, v := range c.classes {
		asc := []row{{"id": 0, "name": "None"}}
		for i, s := range v.Ascensions {
			if s == "" {
				continue
			}
			asc = append(asc, row{"id": i + 1, "name": s, "start": v.AscendStarts[i]})
		}
		out = append(out, row{"id": v.ID, "name": v.Name, "start": v.Start, "ascendancies": asc})
	}
	return out
}

func (c *Calculator) nodeEntries() []row {
	out := []row{}
	for _, n := range c.data.Nodes() {
		entry := row{"id": n.ID, "name": n.Name, "stats": n.Stats, "attribute": n.AttributeChoice}
		if n.AttributeChoice {
			entry["attributeOptions"] = []row{{"id": 1, "name": "Strength"}, {"id": 2, "name": "Dexterity"}, {"id": 3, "name": "Intelligence"}}
		}
		out = append(out, entry)
	}
	return out
}

func (c *Calculator) gemEntries(kind string) []row {
	out := []row{}
	for _, v := range c.Gems {
		if v.unavailable() {
			continue
		}
		if (kind == "supports" && !v.Support) || (kind == "skills" && v.Support) {
			continue
		}
		entry := row{"id": v.ID, "name": v.Name, "ru": v.RU, "description": v.Description, "descriptionRu": v.russianDescription(), "castSeconds": clientmeta.CastSeconds(v.ID), "naturalMaxLevel": slices.Max(v.Levels), "support": v.Support}
		if v.Support {
			_, entry["supportRuleKnown"] = c.rules[v.ID]
			entry["supportFamily"] = c.family(v.ID)
		}
		out = append(out, entry)
	}
	return out
}

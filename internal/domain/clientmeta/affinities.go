package clientmeta

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"
)

type AffinityBonus struct {
	Stat  string
	Value int
}

type Affinity struct {
	Name, Tag   string
	Tier, Index int
	Bonuses     []AffinityBonus
}

type affinityCatalog struct {
	Build      string
	Variants   []Affinity
	Properties map[string][]string
	byName     map[string]Affinity
}

//go:embed affinities.json
var affinityJSON []byte

// Большая таблица описаний нужна только сборкам с этим самоцветом.
var affinities = sync.OnceValue(func() affinityCatalog {
	var d affinityCatalog
	if err := json.Unmarshal(affinityJSON, &d); err != nil {
		panic(err)
	}
	if d.Build != ClientBuild() || len(d.Variants) == 0 || len(d.Properties) == 0 {
		panic("проверьте версию родственных свойств")
	}
	d.byName = map[string]Affinity{}
	for _, v := range d.Variants {
		key := strings.ToLower(v.Name)
		if key == "" || v.Tag == "" || len(v.Bonuses) == 0 || d.byName[key].Name != "" {
			panic(fmt.Sprintf("некорректное родственное свойство %q", key))
		}
		d.byName[key] = v
	}
	return d
})

func Affinities() []Affinity { return affinities().Variants }

func LookupAffinity(line string) (Affinity, bool) {
	line = strings.ToLower(strings.Join(strings.Fields(line), " "))
	for _, prefix := range []string{"grants ", "дарует "} {
		if name, ok := strings.CutPrefix(line, prefix); ok {
			value, found := affinities().byName[strings.TrimSpace(name)]
			return value, found
		}
	}
	return Affinity{}, false
}

var propertyValue = regexp.MustCompile(`[+−-]?(?:[0-9]+(?:[.,][0-9]+)?|#)`)

func PropertyTags(text string) []string {
	text = strings.ReplaceAll(strings.ToLower(text), "ё", "е")
	key := strings.Join(strings.Fields(propertyValue.ReplaceAllString(text, "#")), " ")
	return affinities().Properties[key]
}

package rules

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"fmt"
	"io"
	"maps"
	"math"
	"regexp"
	"slices"
	"sync"

	"gopkg.in/yaml.v3"
)

//go:embed rules.yaml
var embedded []byte

const MaxBytes = 512 << 10

type Values = map[string]float64
type Example struct {
	Input    Values   `yaml:"input" json:"input"`
	Expected *float64 `yaml:"expected" json:"expected"`
}
type Rule struct {
	ID      string    `yaml:"id" json:"id"`
	Name    string    `yaml:"name" json:"name"`
	Inputs  []string  `yaml:"inputs" json:"inputs"`
	Unit    string    `yaml:"unit" json:"unit"`
	When    string    `yaml:"when,omitempty" json:"when,omitempty"`
	Formula string    `yaml:"formula" json:"formula"`
	Tests   []Example `yaml:"tests" json:"tests"`
}
type document struct {
	Events   []Event   `yaml:"events,omitempty"`
	Bindings []Binding `yaml:"bindings,omitempty"`
	Schema   int       `yaml:"schema"`
	Client   string    `yaml:"client"`
	Version  string    `yaml:"version"`
	Rules    []Rule    `yaml:"rules"`
}
type compiled struct {
	Rule
	calc, when expr
	deps       []string
}
type Package struct {
	doc   document
	raw   string
	sha   string
	index map[string]*compiled
	tests int
}

var Active = sync.OnceValue(startup)

var builtin = sync.OnceValue(func() *Package {
	p, err := Load(embedded)
	if err != nil {
		panic(err)
	}
	return p
})

var identifier = regexp.MustCompile("^[a-zA-Z_][a-zA-Z0-9_]{0,62}$")
var units = []string{"percent", "factor", "points", "seconds", "ms", "rate", "damage", "count", "flag", "dps"}

func decode(raw []byte) (document, error) {
	var doc document
	if len(raw) > MaxBytes {
		return doc, fmt.Errorf("пакет больше %d байт", MaxBytes)
	}
	var root yaml.Node
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return doc, err
	}
	if err := structure(&root, 0); err != nil {
		return doc, err
	}
	d := yaml.NewDecoder(bytes.NewReader(raw))
	d.KnownFields(true)
	if err := d.Decode(&doc); err != nil {
		return doc, err
	}
	if d.Decode(new(yaml.Node)) != io.EOF {
		return doc, fmt.Errorf("нужен один документ YAML")
	}
	if doc.Schema != 1 || doc.Client == "" || doc.Version == "" || len(doc.Rules) == 0 || len(doc.Rules) > 512 {
		return doc, fmt.Errorf("нужны schema 1, client, version и от 1 до 512 правил")
	}
	return doc, nil
}

func structure(n *yaml.Node, depth int) error {
	if depth > 16 || n.Kind == yaml.AliasNode || n.Anchor != "" || n.Style&yaml.TaggedStyle != 0 {
		return fmt.Errorf("строка %d: недопустимая структура YAML", n.Line)
	}
	for _, child := range n.Content {
		if err := structure(child, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func Load(raw []byte) (*Package, error) {
	doc, err := decode(raw)
	if err != nil {
		return nil, err
	}
	p := &Package{doc: doc, raw: string(raw), sha: fmt.Sprintf("%x", sha256.Sum256(raw)), index: map[string]*compiled{}}
	for _, r := range doc.Rules {
		if !identifier.MatchString(r.ID) || p.index[r.ID] != nil {
			return nil, fmt.Errorf("повтор или неверный id %q", r.ID)
		}
		p.index[r.ID] = &compiled{Rule: r}
	}
	for _, r := range doc.Rules {
		if err := p.compile(p.index[r.ID]); err != nil {
			return nil, fmt.Errorf("%s: %w", r.ID, err)
		}
	}
	for _, r := range doc.Rules {
		if err := p.check(r); err != nil {
			return nil, fmt.Errorf("%s: %w", r.ID, err)
		}
	}
	if err := p.validateBindings(); err != nil {
		return nil, err
	}
	if err := p.validateEvents(); err != nil {
		return nil, err
	}
	return p, nil
}

// Dependencies возвращает прямые ссылки выражения и условия в порядке имён.
func (p *Package) Dependencies(id string) []string {
	if entry := p.index[id]; entry != nil {
		return slices.Clone(entry.deps)
	}
	return nil
}

// Connections отделяет привязки и события от версии и оформления файла.
func (p *Package) Connections() (map[string]Binding, map[string]Event) {
	bindings := make(map[string]Binding)
	for _, b := range p.doc.Bindings {
		bindings[b.id()] = b
	}
	events := make(map[string]Event)
	for _, event := range p.doc.Events {
		events[event.Skill] = event
	}
	return bindings, events
}

func (p *Package) compile(r *compiled) error {
	if r.Name == "" || !slices.Contains(units, r.Unit) || len(r.Inputs) > 32 {
		return fmt.Errorf("проверьте имя, единицу и входы")
	}
	names := symbols{}
	var err error
	r.calc, err = names.compile(r.Formula)
	if err != nil {
		return err
	}
	if r.When != "" {
		r.when, err = names.compile(r.When)
		if err != nil {
			return err
		}
	}
	for i, k := range r.Inputs {
		if !identifier.MatchString(k) || p.index[k] != nil || slices.Contains(r.Inputs[:i], k) {
			return fmt.Errorf("недопустимый вход %s", k)
		}
		delete(names, k)
	}
	r.deps = slices.Sorted(maps.Keys(names))
	for _, k := range r.deps {
		if p.index[k] == nil {
			return fmt.Errorf("неизвестная переменная %s", k)
		}
	}
	return nil
}

func (p *Package) check(r Rule) error {
	if len(r.Tests) == 0 || len(r.Tests) > 64 {
		return fmt.Errorf("нужно от 1 до 64 тестов")
	}
	for i, x := range r.Tests {
		if x.Expected == nil {
			return fmt.Errorf("тест %d без expected", i+1)
		}
		if _, err := finite(*x.Expected); err != nil {
			return err
		}
		v, err := p.Evaluate(r.ID, x.Input)
		if err != nil {
			return fmt.Errorf("тест %d: %w", i+1, err)
		}
		if math.Abs(v[r.ID]-*x.Expected) > 1e-8 {
			return fmt.Errorf("тест %d: ожидалось %g, получено %g", i+1, *x.Expected, v[r.ID])
		}
		p.tests++
	}
	return nil
}
func (p *Package) Evaluate(id string, input Values) (Values, error) {
	return p.evaluate(id, input, nil)
}

type Step struct {
	ID      string  `json:"id"`
	Formula string  `json:"formula"`
	When    string  `json:"when,omitempty"`
	Value   float64 `json:"value"`
}

// Explain сохраняет фактический порядок зависимостей без повторной обработки YAML.
func (p *Package) Explain(id string, input Values) (Values, []Step, error) {
	var steps []Step
	values, err := p.evaluate(id, input, &steps)
	return values, steps, err
}

func (p *Package) evaluate(id string, input Values, trace *[]Step) (Values, error) {
	r := p.index[id]
	if r == nil {
		return nil, fmt.Errorf("нет формулы %q", id)
	}
	if len(input) != len(r.Inputs) {
		return nil, fmt.Errorf("ожидаются входы %v", r.Inputs)
	}
	scope := make(Values, len(input)+1)
	for _, key := range r.Inputs {
		v, ok := input[key]
		if !ok {
			return nil, fmt.Errorf("нужен вход %s", key)
		}
		if _, err := finite(v); err != nil {
			return nil, err
		}
		scope[key] = v
	}
	return scope, p.walk(r, scope, map[string]bool{}, trace)
}

func (p *Package) walk(r *compiled, scope Values, path map[string]bool, trace *[]Step) error {
	if _, ok := scope[r.ID]; ok {
		return nil
	}
	if path[r.ID] || len(path) > 32 {
		return fmt.Errorf("цикл или слишком длинная цепочка %s", r.ID)
	}
	path[r.ID] = true
	defer delete(path, r.ID)
	for _, k := range r.deps {
		if err := p.walk(p.index[k], scope, path, trace); err != nil {
			return err
		}
	}
	v, err := r.value(scope)
	if err != nil {
		return fmt.Errorf("%s: %w", r.ID, err)
	}
	scope[r.ID] = v
	if trace != nil {
		*trace = append(*trace, Step{ID: r.ID, Formula: r.Formula, When: r.When, Value: v})
	}
	return nil
}

func (r *compiled) value(scope Values) (float64, error) {
	if r.when != nil {
		ok, err := r.when(scope)
		if err != nil || ok == 0 {
			return 0, err
		}
	}
	return r.calc(scope)
}

// При ошибке дополнительной формулы сохраняем диагностику для отчёта.
func Number(id string, args ...float64) float64 {
	p := Active()
	v, err := p.number(id, args)
	if err == nil {
		return v
	}
	recordFailure(err)
	if p != builtin() {
		v, err = builtin().number(id, args)
		if err == nil {
			return v
		}
	}
	return 0
}

func (p *Package) number(id string, args []float64) (float64, error) {
	r := p.index[id]
	if r == nil || len(r.Inputs) != len(args) {
		return 0, fmt.Errorf("неверная сигнатура %s", id)
	}
	scope := make(Values, len(args)+1)
	for i, k := range r.Inputs {
		scope[k] = args[i]
	}
	if err := p.walk(r, scope, map[string]bool{}, nil); err != nil {
		return 0, err
	}
	return scope[id], nil
}

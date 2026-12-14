package rules

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
)

type Request struct {
	ID     string             `json:"id,omitempty" jsonschema:"Идентификатор для get и explain"`
	YAML   string             `json:"yaml,omitempty" jsonschema:"Содержимое проверяемого пакета YAML. По умолчанию активный пакет"`
	Other  string             `json:"other,omitempty" jsonschema:"Второй пакет YAML для compare"`
	Values map[string]float64 `json:"values,omitempty" jsonschema:"Числовые входы для explain"`
}
type Response struct {
	Steps           []Step             `json:"steps,omitempty"`
	MissingEvents   []string           `json:"missingEvents,omitempty"`
	Compatible      bool               `json:"compatible"`
	Reason          string             `json:"reason,omitempty"`
	Status          *Status            `json:"status,omitempty"`
	MissingBindings []string           `json:"missingBindings,omitempty"`
	Events          int                `json:"events"`
	EventsChanged   bool               `json:"eventsChanged,omitempty"`
	Bindings        int                `json:"bindings"`
	BindingChanges  []string           `json:"bindingChanges,omitempty"`
	Version         string             `json:"version"`
	Client          string             `json:"client"`
	SHA256          string             `json:"sha256"`
	Count           int                `json:"count"`
	Tests           int                `json:"tests"`
	IDs             []string           `json:"ids,omitempty"`
	Rule            *Rule              `json:"rule,omitempty"`
	Values          map[string]float64 `json:"values,omitempty"`
	Missing         []string           `json:"missing,omitempty"`
	Changed         []string           `json:"changed,omitempty"`
	Removed         []string           `json:"removed,omitempty"`
	Added           []string           `json:"added,omitempty"`
	Target          string             `json:"target,omitempty"`
	YAML            string             `json:"yaml,omitempty"`
}

func (p *Package) Digest() string { return p.sha }
func (p *Package) Raw() string    { return p.raw }

func Query(op string, in Request) (Response, error) {
	p := Active()
	var err error
	if in.YAML != "" {
		p, err = Load([]byte(in.YAML))
		if err != nil {
			return Response{}, err
		}
	}
	out := Response{Events: len(p.doc.Events), Bindings: len(p.doc.Bindings), Version: p.doc.Version, Client: p.doc.Client, SHA256: p.sha, Count: len(p.index), Tests: p.tests}
	if incompat := p.compatible(builtin()); incompat != nil {
		out.Reason = incompat.Error()
	} else {
		out.Compatible = true
	}
	switch op {
	case "status":
		s := Active().Status()
		out.Status = &s
	case "validate", "test":
	case "list":
		out.IDs = slices.Sorted(maps.Keys(p.index))
	case "export":
		out.YAML = p.raw
	case "get", "explain":
		r := p.index[in.ID]
		if r == nil {
			return Response{}, fmt.Errorf("неизвестная формула %q", in.ID)
		}
		copy := r.Rule
		out.Rule = &copy
		if op == "explain" {
			out.Values, out.Steps, err = p.Explain(in.ID, in.Values)
		}
	case "coverage", "missing":
		for _, e := range Active().doc.Events {
			if !slices.ContainsFunc(p.doc.Events, func(v Event) bool { return e.Skill == v.Skill }) {
				out.MissingEvents = append(out.MissingEvents, e.Skill)
			}
		}
		have := map[string]bool{}
		for _, b := range p.doc.Bindings {
			have[b.id()] = true
		}
		for _, b := range Active().doc.Bindings {
			if !have[b.id()] {
				out.MissingBindings = append(out.MissingBindings, b.id())
			}
		}
		for _, id := range slices.Sorted(maps.Keys(Active().index)) {
			if p.index[id] == nil {
				out.Missing = append(out.Missing, id)
			}
		}
	case "compare":
		var other *Package
		other, err = Load([]byte(in.Other))
		if err == nil {
			out.compare(p, other)
		}
	default:
		return Response{}, fmt.Errorf("неизвестная команда rules %q", op)
	}
	return out, err
}

func (out *Response) compare(p, q *Package) {
	out.Target = q.sha
	out.EventsChanged = !reflect.DeepEqual(p.doc.Events, q.doc.Events)
	out.BindingChanges = diffBindings(p, q)
	for _, id := range slices.Sorted(maps.Keys(p.index)) {
		if q.index[id] == nil {
			out.Removed = append(out.Removed, id)
			continue
		}
		if !reflect.DeepEqual(p.index[id].Rule, q.index[id].Rule) {
			out.Changed = append(out.Changed, id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(q.index)) {
		if p.index[id] == nil {
			out.Added = append(out.Added, id)
		}
	}
}

// Definitions возвращает описания для сравнения двух снимков лиги.
func (p *Package) Definitions() []Rule { return slices.Clone(p.doc.Rules) }

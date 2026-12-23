package build

import (
	"fmt"
	"slices"
)

type ProgressionEdit struct {
	CandidateXML      string `json:"candidate_xml"`
	VerifyTree        bool   `json:"verify_tree,omitempty"`
	IgnoredStartNodes []int  `json:"ignored_start_nodes,omitempty"`
}

func (edit ProgressionEdit) validate() error {
	if len(edit.CandidateXML) == 0 || len(edit.CandidateXML) > MaxXMLSize {
		return fmt.Errorf("для этапа нужен XML размером до 1 МиБ")
	}
	if len(edit.IgnoredStartNodes) > 100 {
		return fmt.Errorf("слишком много стартовых узлов")
	}
	for _, id := range edit.IgnoredStartNodes {
		if id <= 0 || id > 1000000 {
			return fmt.Errorf("неверный идентификатор стартового узла")
		}
	}
	return nil
}

// ConfirmProgression сохраняет план и заметки исходной ревизии и проверяет
// результат обработки XML движком.
func (d *Document) ConfirmProgression(candidate, normalized *Document, edit ProgressionEdit) (*Document, error) {
	before, err := d.Model()
	if err != nil {
		return nil, err
	}
	after, err := normalized.Model()
	if err != nil {
		return nil, err
	}
	if before.Class != after.Class || before.Ascendancy != after.Ascendancy || !CompatibleTree(before.TreeVersion, after.TreeVersion) && !CompatibleTree(after.TreeVersion, before.TreeVersion) {
		return nil, fmt.Errorf("этап рассчитан для другого класса или дерева")
	}
	if edit.VerifyTree {
		if err := verifyProgressionTree(candidate, after, edit.IgnoredStartNodes); err != nil {
			return nil, err
		}
	}
	normalized.progression = d.progression
	if err := normalized.copyNotesFrom(d); err != nil {
		return nil, err
	}
	return normalized, nil
}

func verifyProgressionTree(candidate *Document, after Model, ignored []int) error {
	want, err := candidate.Model()
	if err != nil {
		return err
	}
	if want.Level != after.Level || !slices.Equal(progressionNodes(want.Nodes, ignored), progressionNodes(after.Nodes, ignored)) {
		return fmt.Errorf("Движок не смог применить пассивы и уровень этого этапа")
	}
	return nil
}

func progressionNodes(nodes, ignored []int) []int {
	result := slices.DeleteFunc(slices.Clone(nodes), func(id int) bool { return slices.Contains(ignored, id) })
	slices.Sort(result)
	return result
}

func (d *Document) copyNotesFrom(source *Document) error {
	previous, err := source.root.child("Notes")
	if err != nil {
		return err
	}
	if current, err := d.root.child("Notes"); err != nil {
		return err
	} else if current != nil {
		d.root.remove(current)
	}
	if previous != nil {
		d.root.parts = append(d.root.parts, part{element: previous})
	}
	return nil
}

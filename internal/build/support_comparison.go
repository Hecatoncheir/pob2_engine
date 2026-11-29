package build

import "fmt"

type SupportDraft struct {
	GroupID     int
	Gems        []SkillGroupGem
	TargetIndex int
	SupportIDs  []string
}

func (draft SupportDraft) Validate() error {
	if len(draft.Gems) > 11 || draft.TargetIndex < 1 || draft.TargetIndex > len(draft.Gems) {
		return fmt.Errorf("укажите от 1 до 11 камней и позицию активного умения")
	}
	if len(draft.SupportIDs) < 1 || len(draft.SupportIDs) > 8 {
		return fmt.Errorf("укажите от 1 до 8 поддержек")
	}
	for _, id := range draft.SupportIDs {
		if err := (AddSupportEdit{SupportID: id}).ValidateID(); err != nil {
			return err
		}
	}
	return (SkillGroupEdit{GroupID: draft.GroupID, Gems: draft.Gems}).validate()
}

type SupportComparison struct {
	EffectID string                    `json:"effectId"`
	Before   *float64                  `json:"before"`
	Results  []SupportComparisonResult `json:"results"`
}

type SupportComparisonResult struct {
	SupportID string                  `json:"supportId"`
	After     *float64                `json:"after"`
	Delta     *float64                `json:"delta"`
	Warnings  []string                `json:"warnings"`
	Error     *SupportComparisonError `json:"error"`
}

type SupportComparisonError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

package build

type SkillSupportTarget struct {
	GroupID     uint32
	TargetIndex uint32
	SupportID   string
}

type CompatibleSupports struct {
	EffectID           string              `json:"effectId"`
	Scope              string              `json:"scope"`
	SupportIDs         []string            `json:"supportIds"`
	ExistingSupportIDs []string            `json:"existingSupportIds"`
	Candidate          *SupportEligibility `json:"candidate"`
	Sockets            *SupportSockets     `json:"sockets"`
}

type SupportSockets struct {
	SupportCount        uint32  `json:"supportCount"`
	EnabledSupportCount uint32  `json:"enabledSupportCount"`
	SupportsAllowed     bool    `json:"supportsAllowed"`
	MaxSupportGems      uint32  `json:"maxSupportGems"`
	Capacity            *uint32 `json:"capacity"`
}

type SupportEligibility struct {
	SupportID  string `json:"supportId"`
	Compatible bool   `json:"compatible"`
	ReasonCode string `json:"reasonCode"`
	Reason     string `json:"reason"`
}

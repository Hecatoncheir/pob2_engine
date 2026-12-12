package maintenance

type State struct {
	Status           string `json:"status"`
	InstalledVersion string `json:"installed_version,omitempty"`
	InstalledCommit  string `json:"installed_commit,omitempty"`
	RunningVersion   string `json:"running_version,omitempty"`
	RunningCommit    string `json:"running_commit,omitempty"`
	PreviousVersion  string `json:"previous_version,omitempty"`
	PreviousCommit   string `json:"previous_commit,omitempty"`
	LatestVersion    string `json:"latest_version,omitempty"`
	ReleaseURL       string `json:"release_url,omitempty"`
	Message          string `json:"message,omitempty"`
	RestartRequired  bool   `json:"restart_required,omitempty"`
}

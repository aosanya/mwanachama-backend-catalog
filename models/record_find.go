package models

const (
	DocTestBefore  = "before"
	DocTestAfter   = "after"
	DocTestEquals  = "equals"
	DocTestPresent = "present"
	DocTestAbsent  = "absent"

	DefaultFindLimit = 100
	MaxFindLimit     = 200
)

type DocTest struct {
	Path  string `json:"path"`
	Is    string `json:"is"`
	Value string `json:"value"`
}

type RecordFind struct {
	SubjectID string    `json:"subject_id"`
	Tests     []DocTest `json:"tests"`
	Limit     int       `json:"limit"`
	Cursor    string    `json:"cursor"`
}

type RecordPage struct {
	Records []Record `json:"records"`
	Next    string   `json:"next"`
}

package models

type NumberAdd struct {
	Field  string `json:"field"`
	Amount int64  `json:"amount"`
}

type RecordAdd struct {
	SubjectID string      `json:"subject_id"`
	HolderID  string      `json:"holder_id"`
	ScopeID   string      `json:"scope_id"`
	Adds      []NumberAdd `json:"adds"`
}

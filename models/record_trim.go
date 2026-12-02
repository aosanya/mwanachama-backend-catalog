package models

type RecordTrim struct {
	SubjectID  string   `json:"subject_id"`
	HolderID   string   `json:"holder_id"`
	GroupPath  string   `json:"group_path"`
	GroupValue string   `json:"group_value"`
	Keep       int      `json:"keep"`
	FilePaths  []string `json:"file_paths"`
}

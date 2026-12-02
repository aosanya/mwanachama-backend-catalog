package models

type ErasedRecords struct {
	Count   int      `json:"count"`
	FileIDs []string `json:"file_ids"`
}

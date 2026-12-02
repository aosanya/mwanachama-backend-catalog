package mwanachamacatalog

import (
	"context"

	"github.com/aosanya/mwanachama-backend-catalog/models"
	"gorm.io/gorm"
)

const newestRecordsFirst = "last_updated DESC, created_at DESC, id DESC"

func (m *catalogManager) TrimRecordsOfHolder(ctx context.Context, trim RecordTrim) (ErasedRecords, error) {
	if !m.keepsRecords() {
		return ErasedRecords{}, ErrRecordsNotKept
	}
	if trim.SubjectID == "" || trim.HolderID == "" || trim.GroupValue == "" || trim.Keep < 1 {
		return ErasedRecords{}, ErrInvalidRecord
	}
	group := models.DocFilter{Path: trim.GroupPath, Value: trim.GroupValue}
	if !group.Valid() {
		return ErasedRecords{}, ErrInvalidDocPath
	}
	if err := checkFilePaths(trim.FilePaths); err != nil {
		return ErasedRecords{}, err
	}
	inGroup := func(q *gorm.DB) *gorm.DB {
		return q.Where("subject_id = ? AND holder_id = ?", trim.SubjectID, trim.HolderID).
			Where(m.textAt(group.Path)+" = ?", group.Value)
	}
	return m.removeRecords(ctx, inGroup, newestRecordsFirst, trim.Keep, trim.FilePaths)
}

func (m *catalogManager) textAt(path string) string {
	expr := docPathExpr(m.db, models.DocFilter{Path: path})
	if m.db.Dialector.Name() == "postgres" {
		return expr
	}
	return "CAST(" + expr + " AS TEXT)"
}

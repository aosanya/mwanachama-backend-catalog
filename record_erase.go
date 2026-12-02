package mwanachamacatalog

import (
	"context"

	"gorm.io/gorm"
)

const recordRemovalBatch = 500

const oldestRecordsFirst = "created_at, id"

func (m *catalogManager) EraseRecordsOfHolder(ctx context.Context, holderID string, filePaths ...string) (ErasedRecords, error) {
	if !m.keepsRecords() {
		return ErasedRecords{}, ErrRecordsNotKept
	}
	if holderID == "" {
		return ErasedRecords{}, ErrInvalidRecord
	}
	if err := checkFilePaths(filePaths); err != nil {
		return ErasedRecords{}, err
	}
	ofHolder := func(q *gorm.DB) *gorm.DB { return q.Where("holder_id = ?", holderID) }
	return m.removeRecords(ctx, ofHolder, oldestRecordsFirst, 0, filePaths)
}

func (m *catalogManager) removeRecords(ctx context.Context, narrow func(*gorm.DB) *gorm.DB, order string, skip int, filePaths []string) (ErasedRecords, error) {
	files := newFileIDSet()
	removed := 0
	err := m.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for {
			batch, err := m.recordsToRemove(tx, narrow, order, skip)
			if err != nil || len(batch) == 0 {
				return err
			}
			ids := make([]string, 0, len(batch))
			for _, r := range batch {
				ids = append(ids, r.ID)
				files.add(fileIDsAt(r.Doc, filePaths))
			}
			if err := tx.Table(m.st.Table(roleRecord)).Where("id IN ?", ids).Delete(map[string]any{}).Error; err != nil {
				return err
			}
			removed += len(batch)
		}
	})
	if err != nil {
		return ErasedRecords{}, err
	}
	return ErasedRecords{Count: removed, FileIDs: files.ids}, nil
}

func (m *catalogManager) recordsToRemove(tx *gorm.DB, narrow func(*gorm.DB) *gorm.DB, order string, skip int) ([]Record, error) {
	var rows []map[string]any
	q := narrow(tx.Table(m.st.Table(roleRecord))).Order(order).Offset(skip).Limit(recordRemovalBatch)
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]Record, 0, len(rows))
	for _, row := range rows {
		var r Record
		if err := decode(m.st.Object(roleRecord), row, &r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

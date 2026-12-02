package mwanachamacatalog

import (
	"context"
	"encoding/base64"
	"encoding/json"

	"github.com/aosanya/mwanachama-backend-catalog/models"
	"gorm.io/gorm"
)

const findOrder = "holder_id, scope_id"

func (m *catalogManager) FindRecords(ctx context.Context, find RecordFind) (RecordPage, error) {
	if !m.keepsRecords() {
		return RecordPage{}, ErrRecordsNotKept
	}
	if find.SubjectID == "" {
		return RecordPage{}, ErrInvalidRecord
	}
	limit, err := findLimit(find.Limit)
	if err != nil {
		return RecordPage{}, err
	}
	q := m.records(ctx).Where("subject_id = ?", find.SubjectID)
	if q, err = m.narrowedByTests(q, find.Tests); err != nil {
		return RecordPage{}, err
	}
	if q, err = narrowedPastCursor(q, find.Cursor); err != nil {
		return RecordPage{}, err
	}
	found, err := listOf[Record](m, q.Order(findOrder).Limit(limit+1), roleRecord)
	if err != nil {
		return RecordPage{}, err
	}
	if len(found) <= limit {
		return RecordPage{Records: found}, nil
	}
	found = found[:limit]
	return RecordPage{Records: found, Next: cursorAfter(found[limit-1])}, nil
}

func findLimit(asked int) (int, error) {
	switch {
	case asked == 0:
		return models.DefaultFindLimit, nil
	case asked < 0 || asked > models.MaxFindLimit:
		return 0, ErrInvalidRecord
	}
	return asked, nil
}

func cursorAfter(r Record) string {
	raw, _ := json.Marshal([2]string{r.HolderID, r.ScopeID})
	return base64.RawURLEncoding.EncodeToString(raw)
}

func narrowedPastCursor(q *gorm.DB, cursor string) (*gorm.DB, error) {
	if cursor == "" {
		return q, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return nil, ErrInvalidRecord
	}
	var seen [2]string
	if err := json.Unmarshal(raw, &seen); err != nil {
		return nil, ErrInvalidRecord
	}
	return q.Where("(holder_id > ? OR (holder_id = ? AND scope_id > ?))", seen[0], seen[0], seen[1]), nil
}

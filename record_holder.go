package mwanachamacatalog

import "context"

func (m *catalogManager) ListRecordsOfHolder(ctx context.Context, subjectID, holderID, scopeID string) ([]Record, error) {
	if !m.keepsRecords() {
		return nil, ErrRecordsNotKept
	}
	if subjectID == "" || holderID == "" {
		return nil, ErrInvalidRecord
	}
	q := m.records(ctx).Where("subject_id = ? AND holder_id = ?", subjectID, holderID)
	if scopeID != "" {
		q = q.Where("scope_id = ?", scopeID)
	}
	return listOf[Record](m, q.Order("created_at, scope_id"), roleRecord)
}

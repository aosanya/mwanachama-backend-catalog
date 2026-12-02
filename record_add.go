package mwanachamacatalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/aosanya/mwanachama-backend-catalog/models"
	"gorm.io/gorm"
)

func (m *catalogManager) AddToRecord(ctx context.Context, add RecordAdd) (Record, error) {
	if !m.keepsRecords() {
		return Record{}, ErrRecordsNotKept
	}
	if add.SubjectID == "" || add.HolderID == "" {
		return Record{}, ErrInvalidRecord
	}
	if err := checkNumberAdds(add.Adds); err != nil {
		return Record{}, err
	}
	if !m.onePerHolder(ctx) {
		return m.addUntilItLands(m.db.WithContext(ctx), add)
	}
	var out Record
	err := m.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		holding := Record{SubjectID: add.SubjectID, HolderID: add.HolderID, ScopeID: add.ScopeID}
		if err := lockHolder(tx, holding); err != nil {
			return err
		}
		if err := m.refuseASecondStanding(tx, holding); err != nil {
			return err
		}
		var err error
		out, err = m.addUntilItLands(tx, add)
		return err
	})
	return out, err
}

func checkNumberAdds(adds []models.NumberAdd) error {
	if len(adds) == 0 {
		return ErrInvalidRecord
	}
	if len(adds) > models.MaxDocFilters {
		return ErrInvalidDocPath
	}
	seen := map[string]bool{}
	for _, a := range adds {
		if strings.Contains(a.Field, ".") || !(models.DocFilter{Path: a.Field}).Valid() {
			return ErrInvalidDocPath
		}
		if seen[a.Field] {
			return ErrInvalidRecord
		}
		seen[a.Field] = true
	}
	return nil
}

func (m *catalogManager) addUntilItLands(tx *gorm.DB, add RecordAdd) (Record, error) {
	for attempt := 0; attempt < recordAttempts; attempt++ {
		landed, ok, err := m.addOnce(tx, add)
		if err != nil || ok {
			return landed, err
		}
		if err := m.refuseTheFieldThatIsNotANumber(tx, add); err != nil {
			return Record{}, err
		}
	}
	return Record{}, ErrInvalidRecord
}

func (m *catalogManager) addOnce(tx *gorm.DB, add RecordAdd) (Record, bool, error) {
	statement, args, err := m.addStatement(tx.Dialector.Name(), add)
	if err != nil {
		return Record{}, false, err
	}
	var rows []map[string]any
	if err := tx.Raw(statement, args...).Scan(&rows).Error; err != nil || len(rows) == 0 {
		return Record{}, false, err
	}
	var out Record
	if err := decode(m.st.Object(roleRecord), rows[0], &out); err != nil {
		return Record{}, false, err
	}
	return out, true, nil
}

func (m *catalogManager) refuseTheFieldThatIsNotANumber(tx *gorm.DB, add RecordAdd) error {
	var stored Record
	of := tx.Table(m.st.Table(roleRecord)).Where("subject_id = ? AND holder_id = ? AND scope_id = ?", add.SubjectID, add.HolderID, add.ScopeID)
	if err := m.take(of, roleRecord, &stored, errNoRecord); err != nil {
		if errors.Is(err, errNoRecord) {
			return nil
		}
		return err
	}
	var fields map[string]any
	if err := json.Unmarshal([]byte(stored.Doc), &fields); err != nil {
		return err
	}
	for _, a := range add.Adds {
		value, present := fields[a.Field]
		if _, isNumber := value.(float64); present && !isNumber {
			return fmt.Errorf("%w: %s", ErrRecordFieldNotNumber, a.Field)
		}
	}
	return nil
}

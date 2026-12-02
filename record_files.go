package mwanachamacatalog

import (
	"encoding/json"
	"strings"

	"github.com/aosanya/mwanachama-backend-catalog/models"
)

func checkFilePaths(paths []string) error {
	if len(paths) > models.MaxDocFilters {
		return ErrInvalidDocPath
	}
	for _, p := range paths {
		if !(models.DocFilter{Path: p}).Valid() {
			return ErrInvalidDocPath
		}
	}
	return nil
}

func fileIDsAt(doc string, paths []string) []string {
	var root any
	if err := json.Unmarshal([]byte(doc), &root); err != nil {
		return nil
	}
	var ids []string
	for _, p := range paths {
		ids = append(ids, stringsIn(valueAt(root, strings.Split(p, ".")))...)
	}
	return ids
}

func valueAt(v any, segments []string) any {
	for _, s := range segments {
		object, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = object[s]
	}
	return v
}

func stringsIn(v any) []string {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []string
	for _, e := range list {
		if s, ok := e.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

type fileIDSet struct {
	seen map[string]bool
	ids  []string
}

func newFileIDSet() *fileIDSet {
	return &fileIDSet{seen: map[string]bool{}, ids: []string{}}
}

func (s *fileIDSet) add(ids []string) {
	for _, id := range ids {
		if !s.seen[id] {
			s.seen[id] = true
			s.ids = append(s.ids, id)
		}
	}
}

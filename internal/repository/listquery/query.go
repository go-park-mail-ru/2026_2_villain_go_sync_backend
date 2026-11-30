package listquery

import (
	"fmt"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
)

type Filter struct {
	SQL  string
	Args []any
}

func (f *Filter) Add(predicate string, value any) {
	f.Args = append(f.Args, value)
	f.SQL += " AND " + fmt.Sprintf(predicate, len(f.Args))
}

func (f Filter) Page(params pagination.Params, timestamp, id string, defaultDescending bool) (string, []any) {
	direction, operator := "ASC", ">"
	if params.Descending(defaultDescending) {
		direction, operator = "DESC", "<"
	}
	if params.Cursor != nil {
		f.SQL += fmt.Sprintf(" AND (%s, %s) %s ($%d, $%d)", timestamp, id, operator, len(f.Args)+1, len(f.Args)+2)
		f.Args = append(f.Args, params.Cursor.CreatedAt, params.Cursor.ID)
	}
	f.Args = append(f.Args, params.Limit)
	f.SQL += fmt.Sprintf(" ORDER BY %s %s, %s %s LIMIT $%d", timestamp, direction, id, direction, len(f.Args))
	return f.SQL, f.Args
}

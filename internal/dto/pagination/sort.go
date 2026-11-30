package pagination

import "errors"

const (
	SortNewest = "newest"
	SortOldest = "oldest"
)

func ValidSort(value string) bool {
	return value == "" || value == SortNewest || value == SortOldest
}

func (params *Params) SetSort(sort string) error {
	if !ValidSort(sort) {
		return errors.New("invalid sort")
	}
	if params.Cursor != nil && params.Cursor.Sort != sort {
		return errors.New("cursor does not match sort")
	}
	params.Sort = sort
	return nil
}

func (params Params) Descending(defaultDescending bool) bool {
	return params.Sort == SortNewest || params.Sort == "" && defaultDescending
}

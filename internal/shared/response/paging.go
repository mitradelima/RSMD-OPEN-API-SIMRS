package response

type Paging struct {
	Items any  `json:"items"`
	Meta  Meta `json:"meta"`
}

type Meta struct {
	CurrentPage int `json:"current_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
	LastPage    int `json:"last_page"`
}

func ToPaging(data any, size int, page int, total int) Paging {
	lastPage := (total + size - 1) / size
	meta := Meta{
		CurrentPage: page,
		PerPage:     size,
		Total:       total,
		LastPage:    lastPage,
	}
	return Paging{Items: data, Meta: meta}
}

type PagingNext struct {
	Items    any      `json:"items"`
	MetaNext MetaNext `json:"meta"`
}

type MetaNext struct {
	CurrentPage int  `json:"current_page"`
	PerPage     int  `json:"per_page"`
	HasNext     bool `json:"has_next"`
}

func ToPagingNext[T any](rows []T, page int, size int) PagingNext {
	hasNext := false

	if len(rows) > size {
		hasNext = true
		rows = rows[:size]
	}

	return PagingNext{
		Items: rows,
		MetaNext: MetaNext{
			CurrentPage: page,
			PerPage:     size,
			HasNext:     hasNext,
		},
	}
}

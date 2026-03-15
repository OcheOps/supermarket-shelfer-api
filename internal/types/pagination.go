package types

// PaginationParams for list endpoints.
type PaginationParams struct {
	Page    int
	PerPage int
}

func (p PaginationParams) Offset() int {
	return (p.Page - 1) * p.PerPage
}

func (p PaginationParams) Limit() int {
	return p.PerPage
}

func DefaultPagination() PaginationParams {
	return PaginationParams{Page: 1, PerPage: 50}
}

type PaginatedResult[T any] struct {
	Data       []T `json:"data"`
	Page       int `json:"page"`
	PerPage    int `json:"per_page"`
	TotalCount int `json:"total_count"`
}

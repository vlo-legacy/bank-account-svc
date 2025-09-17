package store

import (
	"math"
	"net/http"
	"strconv"
)

type PaginatedQuery struct {
	PageSize int `json:"pageSize" validate:"gte=0,lte=100"` // temporary fix to start at page 0
	Page     int `json:"page" validate:"gte=1,lte=10000000"`
}

func (pq PaginatedQuery) Parse(r *http.Request) (PaginatedQuery, error) {
	qs := r.URL.Query()

	pageSize := qs.Get("pageSize")
	if pageSize != "" {
		l, err := strconv.Atoi(pageSize)
		if err != nil {
			return pq, nil
		}

		pq.PageSize = l
	}

	page := qs.Get("page")
	if page != "" {
		l, err := strconv.Atoi(page)
		if err != nil {
			return pq, nil
		}

		pq.Page = l + 1 // temporary fix to start at page 0
	}

	return pq, nil
}

func (pq PaginatedQuery) limit() int {
	return pq.PageSize
}

func (pq PaginatedQuery) offset() int {
	return (pq.Page - 1) * pq.PageSize
}

type Metadata struct {
	CurrentPage  int `json:"current_page,omitempty"`
	PageSize     int `json:"page_size,omitempty"`
	FirstPage    int `json:"first_page,omitempty"`
	LastPage     int `json:"last_page,omitempty"`
	TotalRecords int `json:"total_records,omitempty"`
}

func calculateMetadata(totalRecords, page, pageSize int) Metadata {
	if totalRecords == 0 {
		return Metadata{}
	}
	return Metadata{
		CurrentPage:  page,
		PageSize:     pageSize,
		FirstPage:    1,
		LastPage:     int(math.Ceil(float64(totalRecords) / float64(pageSize))),
		TotalRecords: totalRecords,
	}
}

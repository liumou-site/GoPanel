// Params.go 任务中心查询参数。
package task

import (
	"strconv"
	"strings"
)

// QueryRequest 任务列表查询
type QueryRequest struct {
	Id      string // 任务 ID
	Type    string // 分组筛选
	Status  string // 状态筛选
	Keyword string
	Page    int
	Size    int
}

// Normalize 规范化入参（默认分页 1/20，最大 100）
func (q *QueryRequest) Normalize() {
	q.Id = strings.TrimSpace(q.Id)
	q.Type = strings.TrimSpace(q.Type)
	q.Status = strings.TrimSpace(q.Status)
	q.Keyword = strings.TrimSpace(q.Keyword)
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.Size <= 0 {
		q.Size = 20
	}
	if q.Size > 100 {
		q.Size = 100
	}
}

// ParsePage 从查询串解析分页参数
func (q *QueryRequest) ParsePage(page, size string) {
	if v, err := strconv.Atoi(page); err == nil {
		q.Page = v
	}
	if v, err := strconv.Atoi(size); err == nil {
		q.Size = v
	}
}

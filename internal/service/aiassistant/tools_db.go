package aiassistant

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// 只读 SQL 守卫的常量与规则：AI 只能查，不能改。
const (
	dbQueryTimeout  = 10 * time.Second
	dbMaxRows       = 200 // 行数上限
	dbMaxResultSize = 64 << 10
)

var (
	// dbCommentLine 行注释（-- 与 #）与块注释。
	dbCommentLine = regexp.MustCompile(`(?m)--[^\n]*|#[^\n]*`)
	dbCommentBlk  = regexp.MustCompile(`(?s)/\*.*?\*/`)
	// dbForbidden 查询中绝对不允许出现的写文件 / 跨库 / 敏感函数模式。
	dbForbidden = regexp.MustCompile(
		`(?i)\binto\s+(outfile|dumpfile)\b|\bload_file\s*\(|\bload_extension\s*\(|\bpg_read_file\b|\bpg_ls_dir\b|\blo_import\b|\blo_export\b|\bdblink\s*\(|\bfopen\s*\(|\breadfile\s*\(`)
	// dbSelectPrefix 合法查询前缀（去注释、去空白后）。
	dbSelectPrefix = regexp.MustCompile(`(?i)^(select|with|explain)\b`)
	// dbDMLKeyword 数据修改类关键字：无论前缀是 SELECT / WITH / EXPLAIN，
	// 语句中出现这些关键字一律拒绝，避免「只查首个关键字」被绕过。
	dbDMLKeyword = regexp.MustCompile(`(?i)\b(insert|update|delete|replace|merge|truncate|drop|alter|create|attach|detach|pragma|vacuum|reindex|grant|revoke)\b`)
	// dbExplainAnalyze EXPLAIN ANALYZE 会真实执行内部语句，一律拒绝。
	dbExplainAnalyze = regexp.MustCompile(`(?i)^explain\s+(query\s+plan\s+)?analyze\b`)
	// dbSensitiveTables 敏感表 / 元数据表：禁止 AI 直接查询凭据、会话、权限等数据。
	dbSensitiveTables = regexp.MustCompile(`(?i)\b(?:from|join)\s+[\x60"\[]?(?:gopanel_user|gopanel_user_token|gopanel_login_log|gopanel_operation_log|gopanel_kv|rbac_[a-z_]+|api_key[a-z_]*|user|users|user_token|session|sessions|token|tokens|secret[a-z_]*|password[a-z_]*|credential[a-z_]*|sqlite_master|sqlite_schema|sqlite_temp_master)\b`)
	// dbSystemPragma 表值 PRAGMA 函数（可读取表结构等元数据）一并拦截。
	dbSystemPragma = regexp.MustCompile(`(?i)\bpragma_[a-z_]+\s*\(`)
	// dbHasLimit 已带 LIMIT 的查询不再追加上限（交给行数上限兜底）。
	dbHasLimit = regexp.MustCompile(`(?i)\blimit\s+\d`)
)

// DBQuery 执行只读 SQL 查询面板数据库（权限开关关闭时拒绝）。
//
// 守卫顺序：权限 → 语句清洗（去注释）→ 单条语句 → 前缀必须是 SELECT/WITH/EXPLAIN
// → 危险模式黑名单 → 自动补 LIMIT → 超时 + 行数/字节上限。
func (s *Service) DBQuery(sql string) (*aidata.DBQueryResult, error) {
	if enabled, _ := s.ToolAvailability(); !enabled {
		return nil, fmt.Errorf(`AI 数据库查询未开启，请在 AI 助手设置中打开权限`)
	}
	stmt, err := sanitizeSQL(sql)
	if err != nil {
		return nil, err
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), dbQueryTimeout)
	defer cancel()
	start := time.Now()
	rows, err := dbx.WithContext(ctx).Raw(stmt).Rows()
	if err != nil {
		return nil, fmt.Errorf(`查询执行失败：%v`, err)
	}
	defer func() { _ = rows.Close() }()
	result := &aidata.DBQueryResult{ElapsedMs: time.Since(start).Milliseconds()}
	cols, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf(`读取列信息失败：%v`, err)
	}
	result.Columns = cols
	for rows.Next() {
		if len(result.Rows) >= dbMaxRows {
			result.Truncated = true
			break
		}
		values := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err = rows.Scan(ptrs...); err != nil {
			return nil, fmt.Errorf(`读取行数据失败：%v`, err)
		}
		result.Rows = append(result.Rows, normalizeRow(values))
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf(`遍历查询结果失败：%v`, err)
	}
	result.RowCount = len(result.Rows)
	result = capDBQueryResult(result)
	return result, nil
}

// sanitizeSQL 清洗并校验只读 SQL：返回可直接执行的语句。
func sanitizeSQL(raw string) (string, error) {
	stmt := strings.TrimSpace(dbCommentBlk.ReplaceAllString(dbCommentLine.ReplaceAllString(raw, ``), ``))
	stmt = strings.TrimSuffix(stmt, `;`)
	stmt = strings.TrimSpace(stmt)
	if strings.Compare(stmt, ``) == 0 {
		return ``, fmt.Errorf(`SQL 不能为空`)
	}
	if strings.Contains(stmt, `;`) {
		return ``, fmt.Errorf(`一次只能执行一条查询语句`)
	}
	if !dbSelectPrefix.MatchString(stmt) {
		return ``, fmt.Errorf(`仅允许 SELECT / WITH / EXPLAIN 只读查询`)
	}
	if dbExplainAnalyze.MatchString(stmt) {
		return ``, fmt.Errorf(`仅允许只读查询：禁止 EXPLAIN ANALYZE`)
	}
	// WITH ... DELETE 在 SQLite / MySQL / PostgreSQL 里都合法且会真正执行，
	// 且 SELECT 子查询也可能夹带写操作，因此按语句级检查全部只读查询。
	if dbDMLKeyword.MatchString(stmt) {
		return ``, fmt.Errorf(`仅允许只读查询：语句包含数据修改/管理关键字`)
	}
	if dbForbidden.MatchString(stmt) {
		return ``, fmt.Errorf(`查询包含被禁止的函数或子句`)
	}
	if dbSensitiveTables.MatchString(stmt) || dbSystemPragma.MatchString(stmt) {
		return ``, fmt.Errorf(`查询涉及敏感系统表或元数据表，已拒绝`)
	}
	if !dbHasLimit.MatchString(stmt) {
		stmt += fmt.Sprintf(` LIMIT %d`, dbMaxRows)
	}
	return stmt, nil
}

// normalizeRow 把 scan 出来的原始值转成 JSON 友好类型（[]byte→string、time→RFC3339）。
func normalizeRow(values []any) []any {
	out := make([]any, len(values))
	for i, v := range values {
		switch typed := v.(type) {
		case []byte:
			out[i] = string(typed)
		case time.Time:
			out[i] = typed.Format(time.RFC3339)
		default:
			out[i] = v
		}
	}
	return out
}

// capDBQueryResult 按字节预算截断结果行（超出部分丢弃并标记 truncated）。
func capDBQueryResult(result *aidata.DBQueryResult) *aidata.DBQueryResult {
	kept := make([][]any, 0, len(result.Rows))
	size := 0
	for _, row := range result.Rows {
		raw, err := json.Marshal(row)
		if err != nil {
			continue
		}
		if size+len(raw) > dbMaxResultSize {
			result.Truncated = true
			break
		}
		size += len(raw)
		kept = append(kept, row)
	}
	result.Rows = kept
	result.RowCount = len(kept)
	return result
}

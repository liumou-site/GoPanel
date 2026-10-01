// Package repository 数据访问层。
//
// 职责边界：
//   - 每个聚合一个子目录（如 repository/upstream/）；
//   - 文件按操作拆分：list.go / create.go / update.go / delete.go；
//   - 只做数据访问，不含业务规则（业务规则归 service）。
//
// 迁移自旧 backend/repository（GORM，阶段 3），接口保持一致以便业务侧平滑迁移。
package repository

// 事务工具：跨表原子性写入统一经 WithTx 执行。
package store

import "gorm.io/gorm"

// WithTx 开启事务执行 fn，成功提交、失败回滚。
// fn 内使用传入的 tx 句柄（而非 GetDB 单例）。
func WithTx(fn func(tx *gorm.DB) error) error {
	db, err := GetDB()
	if err != nil {
		return err
	}
	return db.Transaction(fn)
}

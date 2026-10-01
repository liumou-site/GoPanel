// validate.go 配置校验与默认值补齐。
//
// 职责：类型归一化 → 连接字段兜底 → 端口兜底。不读环境变量（环境变量接线见 bindings.go）。
package config

// Validate 校验关键配置项并补齐可推断的默认值。
//
// 数据库类型不再要求必填：空值按 DefaultDBType（sqlite）处理，
// 既能被环境变量 DB_TYPE / GOPANEL_DB_TYPE 驱动，也支持无配置文件启动。
func (c *Config) Validate() error {
	normalized, err := NormalizeDBType(c.DB.Type)
	if err != nil {
		return err
	}
	c.DB.Type = normalized
	c.DB.normalize()

	if c.Server.Port == 0 {
		c.Server.Port = DefaultPort
	}
	if c.DB.DatabaseFile != "" && c.DB.Database == "" {
		c.DB.Database = c.DB.DatabaseFile
	}
	return nil
}

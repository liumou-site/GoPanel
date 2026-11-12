// store_app_result.go 商店接口的结果结构（同步 / 卸载 / 安装）。
//
// 与前端 src/api/store.ts 的类型定义一一对应；
// 单独成文件是为了让 store_app_service.go 只保留「列表 / 详情 / 视图组装」。
package service

import (
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// StoreSyncResult 同步仓库的返回数据（json 标签与前端 src/api/store.ts 的同步接口一致）
type StoreSyncResult struct {
	Apps int `json:"apps"` // 本次同步到的应用数量
}

// StoreUninstallResult 卸载应用的返回数据
type StoreUninstallResult struct {
	Logs string `json:"logs"` // 卸载执行输出（docker compose down 输出或动作预览）
	// 关联资源名称清单（仅预览时返回，供卸载对话框展示级联勾选项与数量）
	Sites     []string                     `json:"sites,omitempty"`     // 直挂应用上游的关联网站
	Upstreams []string                     `json:"upstreams,omitempty"` // app_ident 匹配的关联上游
	Nodes     []string                     `json:"nodes,omitempty"`     // app_ident 匹配的关联后端节点
	Databases []*storedata.InstalledDBLink `json:"databases,omitempty"` // 安装时创建的关联数据库
}

// StoreLogsResult 应用日志的返回数据
type StoreLogsResult struct {
	Logs string `json:"logs"` // 容器日志（docker compose logs 输出，带服务名前缀）
}

// StoreApplyResult 安装/升级请求的返回数据。
// 与安装执行结果（StoreInstallResult）字段一致，但 spec 字段不参与输出，
// 保证前端 StoreApplyResult 定义不多字段、不少字段。
type StoreApplyResult struct {
	Ident     string   `json:"ident"`      // 应用标识
	Version   string   `json:"version"`    // 应用版本
	Compose   string   `json:"compose"`    // 渲染后的编排文件内容
	WorkDir   string   `json:"work_dir"`   // 落盘工作目录
	EnvFile   string   `json:"env_file"`   // 明文变量文件路径（统一规范落盘位置）
	Example   string   `json:"example"`    // 脱敏模板文件路径（.env.example）
	Vars      []string `json:"vars"`       // 本次使用的变量（KEY=VALUE 列表）
	Logs      string   `json:"logs"`       // 安装日志（挂载准备 + 启动输出）
	Executed  bool     `json:"executed"`   // 是否执行了启动（docker compose up -d）
	Edited    bool     `json:"edited"`     // 编排文件是否被用户在向导中手工编辑
	AppliedAt uint     `json:"applied_at"` // 落盘时间（Unix 秒）
}

// ToApplyResult 转换安装执行结果为接口返回数据
func (r *StoreInstallResult) ToApplyResult() *StoreApplyResult {
	if r == nil {
		return nil
	}
	return &StoreApplyResult{
		Ident:     r.Ident,
		Version:   r.Version,
		Compose:   r.Compose,
		WorkDir:   r.WorkDir,
		EnvFile:   r.EnvFile,
		Example:   r.Example,
		Vars:      r.Vars,
		Logs:      r.Logs,
		Executed:  r.Executed,
		Edited:    r.Edited,
		AppliedAt: r.AppliedAt,
	}
}

// 入口状态与安全入口引导页 handler（未登录可访问，安全入口白名单内）。
//
// 单独成文件的原因：checkline 门禁要求单文件 ≤ 250 行，auth.go 已接近上限。
package auth

import (
	"strings"

	authdata "cnb.cool/liumou178/GoPanel/internal/model/auth"

	"github.com/gin-gonic/gin"

	safesvc "cnb.cool/liumou178/GoPanel/internal/service/safeentry"
	"cnb.cool/liuyi178/library/response"
)

// Entry 入口状态：安装状态 + 数据库类型 + 安全入口开关。
// 前端 AuthContext 挂载时首个请求，决定渲染登录页、安装向导还是安全入口引导页。
//
// 安全说明：入口启用时**不返回** entryPath/loginPath —— 随机入口只能由用户在
// 浏览器地址栏输入，未登录接口暴露入口会使安全入口形同虚设；已登录用户可在
// 「系统设置 → 安全入口」页面（/manager/safe_entry，走登录鉴权）查看与管理。
//
// @Summary 入口状态（安全入口 + 安装状态）
// @Description 前端挂载时的首个公开接口：返回系统是否已完成安装（installed，未完成时 setupPath 为 /setup，前端据此跳转安装向导）、数据库类型与库名（dbType/dbDatabase，用于安装向导环境检测展示）以及安全入口是否启用（enabled）。出于安全考虑不返回安全入口地址
// @Tags auth
// @Produce json
// @Success 200 {object} response.Response "查询成功"
// @Router /auth/entry [get]
func (h *Handler) Entry(c *gin.Context) {
	installed, err := h.setup.Installed()
	if err != nil {
		// 数据库异常时按「未安装」处理（常见于全新库），由安装向导给出明确错误
		_ = c.Error(err)
		installed = false
	}
	dbType := strings.TrimSpace(h.cfg.DB.Type)
	dbName := h.cfg.DB.Database
	if strings.EqualFold(dbType, `sqlite`) || strings.EqualFold(dbType, `sqlite3`) {
		if strings.Compare(h.cfg.DB.Database, ``) != 0 {
			dbName = h.cfg.DB.Database
		}
		if strings.Compare(dbName, ``) == 0 {
			dbName = h.cfg.DB.Database
		}
	}
	setupPath := ``
	if !installed {
		setupPath = `/setup`
	}
	response.Success(c, "操作成功", authdata.EntryResponse{
		Installed:  installed,
		SetupPath:  setupPath,
		DBType:     dbType,
		DBDatabase: dbName,
		Enabled:    safesvc.SafeEntry.Enabled(),
	})
}

// SafeEntryGuide 安全入口引导页文案（未登录直接访问端口时展示）。
//
// @Summary 安全入口引导页文案
// @Description 安全入口启用后，未登录直接访问端口会看到引导页（不泄露入口地址）。本接口返回引导页所需文案：标题、说明、部署方式与「查看 / 重置安全入口」的操作步骤，前端渲染为 /error/safe-entry 页面
// @Tags auth
// @Produce json
// @Success 200 {object} response.Response "查询成功"
// @Router /auth/safe-entry-guide [get]
func (h *Handler) SafeEntryGuide(c *gin.Context) {
	response.Success(c, "操作成功", authdata.SafeEntryGuideResponse{
		Title:       `管理入口已受保护`,
		Description: `该端口已启用安全入口：登录页不再从根路径进入，因此直接访问端口会看到本提示。`,
		Deploy: authdata.SafeEntryGuideDeploy{
			Kind:       `binary`,
			Label:      `二进制部署`,
			BinaryName: `GoPanel`,
			BinaryPath: `/opt/gopanel/GoPanel`,
			WorkDir:    `/opt/gopanel`,
			ConfigFile: `/etc/gopanel/config.toml`,
		},
		Steps: []authdata.SafeEntryGuideStep{
			{
				Title:       `查看当前安全入口地址`,
				Description: `在服务器终端执行以下命令，会输出随机路径与完整登录地址（安装脚本已创建 gopanel 软链，任意目录均可执行）：`,
				Commands:    []string{`gopanel -se`},
			},
			{
				Title:       `重置安全入口地址`,
				Description: `路径已遗忘时执行以下命令，会生成新的随机路径并打印新地址：`,
				Commands:    []string{`gopanel -sr`},
			},
			{
				Title:       `登录后在系统设置中管理`,
				Description: `登录进入后台后，在「系统设置 → 安全入口」页面可查看、启用/禁用或重置随机路径。`,
				Commands:    []string{},
			},
		},
		ExtraTips: []string{
			`出于安全考虑，本页面不会显示安全入口地址。`,
			`以上命令读取的就是服务正在使用的配置与数据库（/etc/gopanel/config.toml），与面板运行状态一致。`,
			`未创建 gopanel 软链的环境（或自定义安装目录）请到安装目录执行：cd /opt/gopanel && ./GoPanel -se。`,
		},
	})
}

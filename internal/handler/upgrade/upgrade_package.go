// upgrade_package.go 升级包上传、程序信息与重启生效的 HTTP 处理。
// 与 upgrade.go 分离仅为控制单文件行数（门禁上限 250 行）；
// 版本检查 / 忽略 / 下载 / 回滚见 upgrade.go。
package upgrade

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"
	safesvc "cnb.cool/liumou178/GoPanel/internal/service/safeentry"
	"cnb.cool/liumou178/GoPanel/internal/service/upgrade"
	"cnb.cool/liuyi178/library/response"
)

// safeEntryLoginURL 安全入口登录地址（`/<随机路径>/login`；未启用返回空）。
// 重启后登录态可能失效，前端需要它自动跳转到登录入口；入口路径刻意不向
// 未登录请求暴露，而本响应必然来自已鉴权的管理员，可以捎带。
func safeEntryLoginURL() string {
	info := safesvc.SafeEntry.Info()
	if !info.Enabled || strings.Compare(info.LoginURL, ``) == 0 {
		return ``
	}
	return info.LoginURL
}

// Upload 手动上传升级包（与在线下载等效：校验通过后落盘为待替换文件，重启面板生效）。
//
// @Summary 上传升级包
// @Description 上传本地升级包（.tar.gz 压缩包，与在线下载的发布附件一致），校验通过后待重启生效；仅 Linux 二进制部署支持。可选以 checksum 参数（或 checksum_file 附件）提供 SHA256SUMS 摘要，提供后即校验附件本体，未提供则仅校验包内二进制格式
// @Tags upgrade
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "升级包文件（.tar.gz 压缩包）"
// @Param checksum formData string false "预期 SHA256 摘要文本（整份 SHA256SUMS，或「摘要 + 文件名」一行）"
// @Param checksum_file formData file false "SHA256SUMS 文件（与 checksum 等价，二选一）"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "未选择文件 / 部署方式不支持 / 校验失败"
// @Router /upgrade/upload [post]
func (h *Handler) Upload(c *gin.Context) {
	fileHeader, err := c.FormFile(`file`)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "请选择要上传的升级包文件")
		return
	}
	file, err := fileHeader.Open()
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "读取上传文件失败")
		return
	}
	defer func() { _ = file.Close() }()
	checksum, err := readUploadChecksum(c)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	result, err := h.svc.SaveUpload(file, fileHeader.Filename, checksum)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", upgradedata.UploadResponse{
		Path:     result.Path,
		Size:     result.Size,
		SHA256:   result.SHA256,
		Verified: result.ChecksumVerified,
		Message:  "升级包已上传，重启面板后生效",
	})
}

// readUploadChecksum 读取上传请求里的摘要凭据：表单文本 checksum 优先，
// 其次 checksum_file 附件（用户手上有的是发布页的 SHA256SUMS 文件）。
func readUploadChecksum(c *gin.Context) (upgrade.UploadChecksum, error) {
	if text := strings.TrimSpace(c.PostForm(`checksum`)); strings.Compare(text, ``) != 0 {
		return upgrade.UploadChecksum{Sums: text, AssetName: strings.TrimSpace(c.PostForm(`checksum_name`))}, nil
	}
	fileHeader, err := c.FormFile(`checksum_file`)
	if err != nil {
		// 没传摘要附件：属正常情况，未提供摘要
		return upgrade.UploadChecksum{}, nil
	}
	file, err := fileHeader.Open()
	if err != nil {
		return upgrade.UploadChecksum{}, fmt.Errorf(`读取校验和文件失败: %w`, err)
	}
	defer func() { _ = file.Close() }()
	// 摘要文件本身很小，限长读取避免被超大文件拖垮内存
	body, err := io.ReadAll(io.LimitReader(file, maxChecksumFileSize))
	if err != nil {
		return upgrade.UploadChecksum{}, fmt.Errorf(`读取校验和文件失败: %w`, err)
	}
	return upgrade.UploadChecksum{Sums: string(body)}, nil
}

// maxChecksumFileSize 校验和文件读取上限（64KB，与下载路径的 SHA256SUMS 口径一致）
const maxChecksumFileSize = 64 << 10

// About 程序信息。
//
// @Summary 程序信息
// @Description 返回程序版本、构建时间、发行包等构建期信息
// @Tags upgrade
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /upgrade/about [get]
func (h *Handler) About(c *gin.Context) {
	response.Success(c, "操作成功", h.svc.About())
}

// Restart 重启面板使下载的升级包生效。
//
// @Summary 重启服务
// @Description 重启面板服务以应用更新
// @Tags upgrade
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /upgrade/restart [post]
func (h *Handler) Restart(c *gin.Context) {
	if !h.svc.HasPending() {
		response.BadRequest(c, "当前没有待生效的升级包，请先下载升级包")
		return
	}
	// 延迟到响应写出后再重启，避免请求方拿到连接错误
	go func() {
		time.Sleep(1200 * time.Millisecond)
		_ = upgrade.RestartProcess()
	}()
	response.Success(c, "操作成功", upgradedata.RestartResponse{
		Restart:  true,
		Message:  "面板即将重启，重启后自动完成程序替换（页面数据可能短暂不可用）",
		LoginURL: safeEntryLoginURL(),
	})
}

// ServiceRestart 重启面板服务（无需待生效升级包，系统设置入口）。
//
// @Summary 重启面板
// @Description 原地重启面板进程（exec 自身，PID 不变；如有待生效升级包会顺带生效）。
// @Description 二次确认：confirm 参数必须为「重启」，防止误触。
// @Tags upgrade
// @Produce json
// @Param confirm query string true "二次确认信息，必须为「重启」"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "确认信息不符或当前平台不支持自重启"
// @Router /upgrade/service_restart [post]
func (h *Handler) ServiceRestart(c *gin.Context) {
	if strings.Compare(strings.TrimSpace(c.Query("confirm")), `重启`) != 0 {
		response.BadRequest(c, "二次确认信息不符，请输入「重启」")
		return
	}
	if !h.svc.Restartable() {
		response.BadRequest(c, "当前平台不支持面板内自重启，请在命令行 / systemd 中重启服务")
		return
	}
	// 延迟到响应写出后再重启，避免请求方拿到连接错误
	go func() {
		time.Sleep(1200 * time.Millisecond)
		_ = upgrade.RestartProcess()
	}()
	response.Success(c, "操作成功", upgradedata.RestartResponse{
		Restart:  true,
		Message:  "面板即将重启，期间页面数据可能短暂不可用",
		LoginURL: safeEntryLoginURL(),
	})
}

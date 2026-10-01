// 容器配置导出：编排来源导出原始 yml、非编排来源逐容器反推，以及全量 ZIP。
package docker

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou.site/GoPanel/internal/response"
	dockersvc "cnb.cool/liumou.site/GoPanel/internal/service/docker"
)

// sourceHeaderName 告知前端本次导出内容来源（compose=原始编排文件，derived=反推）。
const sourceHeaderName = `X-GoPanel-Export-Source`

// ContainerExport 导出单个容器配置（Content-Disposition 直接落盘）。
//
// 参数：id（容器名或 ID，必填）
// 返回：text/yaml 附件。
//   - 容器由 compose 编排创建且原始文件可读 → 原始编排文件 <项目名>-<文件名>.yml（含全部服务）
//   - 否则 → 逐容器反推 <容器名>-compose.yml
//
// @Summary 导出容器配置
// @Description 导出指定容器的配置（含挂载、端口与环境变量）
// @Tags docker
// @Produce json
// @Param id query string true "容器ID或名称"
// @Success 200 {object} string "操作成功"
// @Router /manager/docker/container_export [get]
func (h *Handler) ContainerExport(c *gin.Context) {
	id := c.Query("id")
	if id == `` {
		response.BadRequest(c, "id 参数不能为空")
		return
	}
	result, err := h.svc.ExportCompose(id)
	if err != nil {
		response.ServerError(c, "导出容器配置失败: "+err.Error())
		return
	}
	c.Header(sourceHeaderName, string(result.Source))
	writeYAML(c, result.FileName, result.Content)
}

// ContainerExportAll 全量导出：ZIP 内含编排项目原文与独立容器的反推配置，另附 README 清单。
//
// 参数：exclude_self=1 时跳过当前面板自身容器（默认 0，全量导出）
// 返回：application/zip 附件 gopanel-containers-<时间戳>.zip
//
// @Summary 导出全部容器配置
// @Description 导出所有容器的配置清单
// @Tags docker
// @Produce json
// @Success 200 {object} string "操作成功"
// @Router /manager/docker/container_export_all [get]
func (h *Handler) ContainerExportAll(c *gin.Context) {
	excludeSelf := c.Query("exclude_self") == `1`
	result, err := h.svc.ExportAllCompose(excludeSelf)
	if err != nil {
		if errors.Is(err, dockersvc.ErrNoContainers) {
			response.NotFound(c, "没有可导出的容器")
			return
		}
		response.ServerError(c, "导出容器配置失败: "+err.Error())
		return
	}
	c.Header(sourceHeaderName, string(dockersvc.SourceCompose))
	c.Header(`Content-Disposition`, contentDisposition(allArchiveName()))
	c.Data(http.StatusOK, `application/zip`, result.Content)
}

// writeYAML 输出 YAML 附件响应。
func writeYAML(c *gin.Context, filename string, content []byte) {
	c.Header(`Content-Disposition`, contentDisposition(filename))
	c.Data(http.StatusOK, `text/yaml; charset=utf-8`, content)
}

// contentDisposition 生成兼容中文/特殊字符的 Content-Disposition
// （同时给出 ASCII 回退名与 RFC 5987 的 UTF-8 文件名）。
func contentDisposition(filename string) string {
	ascii := `container-compose.yml`
	if filename != `` && isASCII(filename) {
		ascii = filename
	}
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, ascii, url.PathEscape(filename))
}

// allArchiveName 生成全量导出包文件名（含时间戳，避免多次下载混淆）。
func allArchiveName() string {
	return fmt.Sprintf(`gopanel-containers-%s.zip`, time.Now().Format(`20060102-150405`))
}

// isASCII 判断文件名是否全为 ASCII（用于选择 Content-Disposition 回退名）。
func isASCII(s string) bool {
	for _, r := range s {
		if r > 127 {
			return false
		}
	}
	return true
}

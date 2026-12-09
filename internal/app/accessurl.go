// accessurl.go 安装完成后打印的「访问面板」地址。
//
// 从 service.go 独立成文件的原因：本文件触及 .gvt 门禁的单文件 300 行上限，
// 而这一段是自成一体的主题——「装完了到底该访问哪个地址」。它遍历本机各网卡
// IPv4 逐个拼完整 URL（internal/netaddr），不再给 `http://<本机IP>:12395`
// 这种要用户自己替换的占位符；多网卡机器（云主机内网 + 公网弹性 IP、
// Docker 网桥、虚拟网卡）本来也不知道该用哪个。
//
// 与 service.go 的边界：service.go 负责 systemd 服务的注册与生命周期，
// 这里只负责「安装成功后往 stdout 打哪几条地址」——不碰 unit 文件、
// 不碰 glsm，读配置失败也不算错误（见 printAccessURLs 的说明）。
package app

import (
	"fmt"
	"io"
	"os"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/netaddr"
)

// printAccessURLs 打印面板访问地址：遍历本机所有非回环网卡的 IPv4，
// 逐个拼成可直接粘贴的完整 URL（多网卡机器不必再猜该用哪个 IP），
// 回环地址单列一条（SSH 端口转发 / 本机反代场景用）。
//
// 站点地址（域名 / 反代部署）优先取 GOPANEL_BASE_URL / config.server.site_url：
// 那种场景下网卡 IP 拼出来的地址一律不通，多列只会误导。
//
// 本函数在服务安装成功后调用，配置读取失败不算错误——按默认端口拼即可，
// 网卡地址与端口无关，装完了就是能访问。
func printAccessURLs(out io.Writer) {
	_, _ = fmt.Fprintln(out, "访问面板（首次访问按向导初始化管理员）：")
	for _, u := range netaddr.URLsProto(accessSiteURL(), accessPort(), accessTLS()) {
		_, _ = fmt.Fprintln(out, "  "+u)
	}
}

// accessConfig -install 等命令读取面板配置：主配置缺失时先按默认模板生成
// （ensureMainConfig），让安装完成打印的访问地址直接取到 HTTPS 协议头与真实端口。
// 读取失败按 nil 处理（调用方回退内置默认值），安装输出不因配置问题中断。
func accessConfig() *config.Config {
	cfg, err := config.Load(ensureMainConfig(resolveConfigFile("")))
	if err != nil {
		return nil
	}
	return cfg
}

// accessTLS 面板是否以 HTTPS 直出：决定打印地址的协议头（配置读不到按默认开启）。
func accessTLS() bool {
	cfg := accessConfig()
	return cfg != nil && cfg.Server.TLSEnable
}

// accessPort 面板监听端口：配置读不到时用内置默认端口（12395）。
func accessPort() int {
	if cfg := accessConfig(); cfg != nil && cfg.Server.Port > 0 {
		return cfg.Server.Port
	}
	return config.DefaultPort
}

// accessSiteURL 显式配置的站点地址（域名 / 反代部署）：环境变量优先，其次配置文件。
// 环境变量先取是为了不依赖配置文件是否可读——排障时经常只剩一个变量。
func accessSiteURL() string {
	if v := strings.TrimSpace(os.Getenv(envBaseURL)); strings.Compare(v, "") != 0 {
		return v
	}
	if cfg := accessConfig(); cfg != nil {
		return cfg.Server.SiteURL
	}
	return ""
}

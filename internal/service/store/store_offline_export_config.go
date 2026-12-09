// store_offline_export_config.go 导出的专用配置文件（app.toml）生成。
// 核心约定：架构仅保留当前宿主机架构（导出包不可跨架构安装）、部署类型单一化、
// 版本取实际安装版本；渠道镜像与镜像相关参数固化为本机安装时的实际值
// （变量表取自本机 .env，安装时写入的实际值），其余声明段原样保留——目标机
// 安装时按同一规范重新注入，与本机安装产物一致。
package service

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/service/envfile"

	"go.uber.org/zap"
	"gopkg.in/yaml.v3"
)

// InstalledExportConfig 生成导出的专用配置文件（app.toml）内容。
// 核心约定：架构仅保留当前宿主机架构（导出包不可跨架构安装）、部署类型单一化、
// 版本取实际安装版本；渠道镜像与镜像相关参数固化为本机安装时的实际值。
func (s *StoreService) InstalledExportConfig(id uint) ([]byte, error) {
	src, err := s.loadExportSource(id)
	if err != nil {
		return nil, err
	}
	spec := s.exportSpec(src)
	if spec == nil {
		return nil, fmt.Errorf(`应用描述解析失败，无法导出`)
	}
	out, err := spec.MarshalTOML()
	if err != nil {
		return nil, fmt.Errorf(`生成配置文件失败: %v`, err)
	}
	header := strings.Join([]string{
		`# 由 GoPanel 应用商店导出的离线安装专用配置（导出主机架构：` + HostArch() + `）`,
		`# 该安装包仅支持上述架构；compose 模板与安装参数取自应用描述原文，`,
		`# 镜像引用已按导出主机实际安装的版本固化，安装时镜像从本地归档加载。`,
		``,
	}, "\n")
	logger.Info(`导出离线安装配置`,
		zap.String(`ident`, src.spec.Ident), zap.String(`version`, src.version),
		zap.String(`type`, src.typ), zap.String(`arch`, HostArch()))
	return []byte(header + string(out)), nil
}

// exportRenderWarnings 模拟目标机安装渲染：按导出配置的参数默认值与渠道镜像
// 渲染 compose 里的镜像引用，仍含未解析变量或为空的条目给出提示。
// 数据源是导出配置本身（exportSpec），与本机 .env 无关——检查的是目标机视角。
func (s *StoreService) exportRenderWarnings(src *storeExportSource) []string {
	if strings.Compare(src.typ, StoreTypeDocker) != 0 || strings.Compare(src.spec.Compose, ``) == 0 {
		return nil
	}
	spec := s.exportSpec(src)
	if spec == nil {
		return nil
	}
	vars, _ := BuildStoreVars(spec, nil, nil)
	ApplyStoreChannelVars(spec, ``, vars)
	images := composeSpecImages(src.spec.Compose)
	warnings := make([]string, 0, 2)
	for svc, image := range images {
		if strings.Compare(image, ``) == 0 {
			warnings = append(warnings, fmt.Sprintf(`服务 %s 未声明镜像或引用了导出包无法预知的变量，目标机安装时请检查编排文件`, svc))
			continue
		}
		if rendered := RenderStoreTemplate(image, vars); strings.Contains(rendered, `${`) {
			warnings = append(warnings, fmt.Sprintf(
				`服务 %s 的镜像引用 %s 含安装参数占位符：目标机安装时按参数默认值渲染，与导出镜像不一致时请在安装向导中核对`, svc, image))
		}
	}
	return warnings
}

// exportSpec 构造导出用的应用描述（复制自应用描述原文并按导出约定改写）：
//   - arch 仅保留当前宿主机架构（用户要求：导出包仅支持当前宿主机架构）；
//   - type 固化为安装时所选的单一类型（离线包只承载一种部署形态）；
//   - version 取实际安装的版本；
//   - 渠道镜像固化为本机安装时解析的实际值（${VAR} 引用按 .env 渲染到具体镜像），
//     compose 模板里以 ${KEY} 引用镜像的安装参数同步固化为实际值——两者都只
//     钉「镜像引用」，其余参数（端口 / 挂载等）保持应用描述默认值，安装向导照常可调；
//   - 声明段（挂载 / 端口 / 健康检查 / 网络 / 数据库 / 权限）原样保留：
//     目标机安装时按同一规范重新注入，与本机安装产物一致。
//
// 变量表取自本机 .env（安装时写入的实际值），.env 缺失时按应用描述默认值兜底。
func (s *StoreService) exportSpec(src *storeExportSource) *StoreAppSpec {
	envVars := s.exportEnvVars(src.workDir)
	// 该内置变量随「安装版本即镜像 tag」改造引入，历史安装的 .env 里没有：
	// 用 CHANNEL_IMAGE 的实际 tag 段补齐，否则导出镜像会被渲染成 `repo:`（空 tag）
	if strings.Compare(strings.TrimSpace(envVars[storeVarImageTag]), ``) == 0 {
		envVars[storeVarImageTag] = storeImageTagOf(envVars[storeVarChannelImage])
	}
	spec := *src.spec
	spec.Types = []string{src.typ}
	spec.Type = src.typ
	spec.Version = src.version
	spec.Arch = []string{HostArch()}
	// 部署类型单一化后，未选形态的描述段必须一并丢弃：否则双形态应用
	//（compose + [binary] 共存）装成 binary 导出会带上 compose 模板，
	// 被导入端 ParseStoreApp 的一致性校验拒绝（「compose 但 type 不含 docker」，
	// docker 导出带 [binary] 同理），导致导出包无法导入。
	switch src.typ {
	case StoreTypeBinary, StoreTypePackage:
		spec.Compose = ``
	case StoreTypeDocker:
		spec.Binary = nil
		spec.Package = nil
	}
	if strings.Compare(src.typ, StoreTypePackage) != 0 {
		spec.Package = nil
	}
	if strings.Compare(src.typ, StoreTypeBinary) != 0 {
		spec.Binary = nil
	}
	// 镜像引用固化：渠道镜像 + 镜像引用到的安装参数
	imageKeys := storeImageTemplateKeys(src.spec.Compose, src.spec.Channels)
	channels := make([]StoreChannel, 0, len(src.spec.Channels))
	for _, ch := range src.spec.Channels {
		if strings.Compare(ch.Image, ``) != 0 {
			ch.Image = renderStoreChannelImage(ch.Image, envVars)
		}
		channels = append(channels, ch)
	}
	spec.Channels = channels
	options := make([]StoreOption, 0, len(src.spec.Options))
	for _, opt := range src.spec.Options {
		if _, hit := imageKeys[opt.Key]; hit {
			if value := envVars[opt.Key]; strings.Compare(value, ``) != 0 {
				opt.Default = value
			}
		}
		options = append(options, opt)
	}
	spec.Options = options
	spec.Raw = nil
	return &spec
}

// exportEnvVars 读取应用工作目录 .env 为变量表（安装时写入的实际值）。
// 文件缺失（安装未完成等）返回空表，由调用方按应用描述默认值兜底。
func (s *StoreService) exportEnvVars(workDir string) map[string]string {
	vars := map[string]string{}
	content, err := envfile.Read(filepath.Join(workDir, envfile.FileName))
	if err != nil {
		return vars
	}
	for _, key := range envfile.Keys(content) {
		if value, ok := envfile.Lookup(content, key); ok {
			vars[key] = value
		}
	}
	return vars
}

// storeImageTemplateKeys 从 compose 模板与渠道镜像模板中收集「镜像引用用到的
// 变量键」：值形如 ${KEY} 或 ${KEY:-default} 的才算（:${ 前缀覆盖带默认值的写法）。
// 导出时这些参数的默认值钉为本机实际值，保证目标机渲染出的镜像与归档一致。
func storeImageTemplateKeys(composeText string, channels []StoreChannel) map[string]struct{} {
	keys := map[string]struct{}{}
	collect := func(text string) {
		for _, m := range storeImageVarRe.FindAllStringSubmatch(text, -1) {
			if key := strings.TrimSpace(m[1]); strings.Compare(key, ``) != 0 {
				keys[key] = struct{}{}
			}
		}
	}
	images := composeSpecImages(composeText)
	for _, image := range images {
		collect(image)
	}
	for _, ch := range channels {
		collect(ch.Image)
	}
	return keys
}

// storeImageVarRe 镜像模板变量引用：${KEY} 与 ${KEY:-default} 两种写法
var storeImageVarRe = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::[^}]*)?\}`)

// composeSpecImages 解析 compose 模板文本，返回各服务的 image 原文（未声明为空串）。
// 只读解析，供导出预览的渲染模拟使用。
func composeSpecImages(composeText string) map[string]string {
	out := map[string]string{}
	var doc struct {
		Services map[string]struct {
			Image string `yaml:"image"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal([]byte(composeText), &doc); err != nil {
		return out
	}
	for name, svc := range doc.Services {
		out[name] = strings.TrimSpace(svc.Image)
	}
	return out
}

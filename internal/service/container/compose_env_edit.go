// compose_env_edit.go 编排项目的 .env 环境变量读写：纯文本写回 / 读取 compose
// 文件同目录下的 .env（KEY=VALUE，# 注释原样保留），不走 YAML 转换。
//
// 统一规范：手动添加的服务与商店安装的服务共用同一套 .env 规则
// （位置 = 项目根目录、明文、注释与未知键一律保留），
// 读写实现收敛在 internal/service/envfile。
package container

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/service/envfile"
)

// SaveComposeEnv 把编辑后的文本写回编排项目的 .env 文件（项目级）。
// .env 不存在时自动创建；空文本即清空 .env。
func (s *Service) SaveComposeEnv(project, content string) (*ComposeEnvView, error) {
	return s.SaveComposeEnvAt(project, content, ``)
}

// SaveComposeEnvAt 把编辑后的文本写回指定引擎上编排项目的 .env 文件。
func (s *Service) SaveComposeEnvAt(project, content, endpoint string) (*ComposeEnvView, error) {
	if strings.Compare(strings.TrimSpace(project), ``) == 0 {
		return nil, fmt.Errorf(`项目名不能为空`)
	}
	if err := envfile.Validate(content); err != nil {
		return nil, err
	}
	dir, err := s.composeDirHostAt(project, endpoint)
	if err != nil {
		return nil, err
	}
	if strings.Compare(dir, ``) == 0 {
		return nil, fmt.Errorf(`未找到编排项目 %s 的配置文件`, project)
	}
	// 统一规范：首次保存时补上说明头（已有说明则原样保留），旧格式无引号值也会被规范化
	content = envfile.BuildManual(content)
	if err := envfile.Validate(content); err != nil {
		return nil, err
	}
	envPath := envfile.ManualEnvPath(dir)
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		return nil, fmt.Errorf(`写入 .env 失败: %v`, err)
	}
	// 脱敏模板：从当前 .env 提取键名生成（已存在则不覆盖）
	variables := map[string]string{}
	for _, key := range envfile.Keys(content) {
		variables[key] = ``
	}
	if _, err := envfile.WriteExample(filepath.Join(dir, envfile.ExampleFileName), variables); err != nil {
		return nil, fmt.Errorf(`写入变量模板失败: %v`, err)
	}
	return &ComposeEnvView{Name: project, Dir: dir, EnvPath: envPath, Exists: true, Content: content,
		Example: envfile.ExampleFileName}, nil
}

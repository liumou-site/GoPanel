// store_channel_preview.go 渠道镜像地址预览（安装向导第 1 步）。
//
// 安装向导第 1 步选择「版本类型」后，用户需要在原地看到本次安装实际会拉取的
// 完整镜像地址（渠道 image 可能引用安装参数、镜像源等变量，形如
// `${MIRROR}/${NAME}:${TAG}`，且引用的变量值本身还可能再含 ${}）。
// 该地址此前只有走到第 2 步（生成编排）才可见，本接口把渲染前移：
// 不校验必填参数、不解析数据库、不准备挂载，只做变量渲染，
// 保证参数尚未填全时也能实时给出地址（失败不阻断安装向导）。
package service

import (
	"sort"
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// StoreChannelImageView 渠道镜像地址预览结果
type StoreChannelImageView struct {
	Channel     string `json:"channel"`      // 命中的渠道名（空请求回退缺省渠道）
	ChannelName string `json:"channel_name"` // 渠道展示名（稳定版 / 测试版 / 开发版）
	Image       string `json:"image"`        // 渲染完成的完整镜像地址（含 registry / 仓库 / tag）
	// Template 渠道声明的镜像模板（含 ${VAR} 占位，未渲染），便于用户看清地址由哪些参数拼出
	Template string `json:"template"`
	// Unresolved 镜像模板引用但当前尚无取值的变量名（用户尚未填写），空表示地址已是最终形态。
	// 渲染器把未知变量替换为空串，故只能从模板侧的引用名反查，不能从渲染结果里扫 ${}。
	Unresolved []string `json:"unresolved"`
	// Values 本次渲染实际采用的变量取值（服务端**收到**的参数，非前端打算提交的）。
	// 用途是让「参数到底有没有传上来」可自证：前端选了「国内加速」却仍渲染出默认源时，
	// 对比此处与界面所选即可判定是取值链路断了，而不用靠猜（见 ISSUE #127）。
	Values []StoreVariable `json:"values"`
	// TagOverridden 应用描述把镜像 tag 写死（未引用 ${STORE_IMAGE_TAG}），
	// Image 的 tag 段已按本次安装版本兜底改写。界面据此说明「地址与描述不同」的原因。
	TagOverridden bool `json:"tag_overridden"`
	// AppliedTag 本次实际生效的镜像标签（改写与未改写都是它决定了拉取的 tag）
	AppliedTag string `json:"applied_tag"`
}

// PreviewStoreChannelImage 渲染指定渠道的完整镜像地址（未选定平台版本 tag 的场景）。
func (s *StoreService) PreviewStoreChannelImage(app *storedata.App, channel string, values map[string]string) (*StoreChannelImageView, error) {
	return s.PreviewStoreChannelImageTag(app, channel, values, ``)
}

// PreviewStoreChannelImageTag 渲染指定渠道的完整镜像地址（第 1 步实时展示用）。
// 只做变量渲染：不触发安装门禁与数据库 / 挂载解析，参数缺失时返回带占位的结果。
// tag 非空时按选定平台版本覆盖 STORE_APP_VERSION —— 否则预览显示商店描述版本、
// 实际安装拉的是最新 tag，两处地址对不上。
func (s *StoreService) PreviewStoreChannelImageTag(app *storedata.App, channel string, values map[string]string, tag string) (*StoreChannelImageView, error) {
	spec, err := ParseStoreApp([]byte(app.Spec))
	if err != nil {
		return nil, err
	}
	ch := ResolveStoreChannel(spec, channel)
	vars, _ := BuildStoreVars(spec, values, nil)
	version := strings.TrimSpace(tag)
	if strings.Compare(version, ``) != 0 {
		vars[builtinStoreVarPrefix+`APP_VERSION`] = version
	}
	// 与安装执行同源：独立镜像标签参数跟随安装版本，预览地址才与实际拉取一致
	applyStoreImageTagVars(spec, vars, channel, version)
	ApplyStoreChannelVars(spec, channel, vars)
	// 描述把 tag 写死（如 2fauth 的 `2fauth/2fauth:8.0.2`）时按本次安装版本改写，
	// 否则预览显示描述版本、安装也拉描述版本，用户选的版本形同虚设
	overridden := applyStoreChannelImageTag(vars, storeChannelImageTarget(spec, channel, version))
	return &StoreChannelImageView{
		Channel:       ch.Name,
		ChannelName:   ch.Label,
		Image:         vars[storeVarChannelImage],
		Template:      ch.Image,
		Unresolved:    storeUnresolvedVars(ch.Image, vars),
		Values:        storeRelevantVars(ch.Image, vars),
		TagOverridden: overridden,
		AppliedTag:    vars[storeVarImageTag],
	}, nil
}

// storeUnresolvedVars 取出引用但尚无取值的变量名（去重、保序）。
// 变量引用可能嵌套（值里还含 ${}），逐轮展开模板引用的名字集合，
// 直到不再引入新名字；最终过滤掉已有取值的键即为「未解析」。
func storeUnresolvedVars(template string, vars map[string]string) []string {
	pending := storeVarRefs(template)
	seen := map[string]bool{}
	unresolved := make([]string, 0)
	for len(pending) > 0 {
		name := pending[0]
		pending = pending[1:]
		if seen[name] {
			continue
		}
		seen[name] = true
		value, ok := vars[name]
		if !ok || strings.Compare(strings.TrimSpace(value), ``) == 0 {
			unresolved = append(unresolved, name)
			continue
		}
		// 已有取值：该值本身可能又引用别的变量，继续展开
		pending = append(pending, storeVarRefs(value)...)
	}
	return unresolved
}

// storeVarRefs 提取文本里的 ${VAR} 引用名（去重、保序）
func storeVarRefs(text string) []string {
	out := make([]string, 0)
	seen := map[string]bool{}
	for i := 0; i < len(text); i++ {
		start := strings.Index(text[i:], `${`)
		if start < 0 {
			break
		}
		start += i
		rest := text[start+2:]
		end := strings.Index(rest, `}`)
		if end < 0 {
			break
		}
		name := strings.TrimSpace(rest[:end])
		if strings.Compare(name, ``) != 0 && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
		i = start + 1
	}
	return out
}

// storeRelevantVars 取出镜像模板真正引用到的变量取值（去重、按名升序）。
// 只回显参与拼地址的键：整张变量表含密码等敏感参数，不该出现在预览响应里。
func storeRelevantVars(template string, vars map[string]string) []StoreVariable {
	names := make([]string, 0)
	seen := map[string]bool{}
	pending := storeVarRefs(template)
	for len(pending) > 0 {
		name := pending[0]
		pending = pending[1:]
		if seen[name] {
			continue
		}
		seen[name] = true
		value, ok := vars[name]
		if !ok || strings.Compare(strings.TrimSpace(value), ``) == 0 {
			continue
		}
		names = append(names, name)
		// 值里可能再引用别的变量（嵌套），一并向内展开
		pending = append(pending, storeVarRefs(value)...)
	}
	sort.Strings(names)
	out := make([]StoreVariable, 0, len(names))
	for _, name := range names {
		out = append(out, StoreVariable{Key: name, Value: vars[name]})
	}
	return out
}

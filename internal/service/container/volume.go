// volume.go 卷管理：创建 / 删除。
//
// 与 infra.go 的只读查询、infra_clean.go 的「清理未使用卷」互补，补齐卷的
// 写操作。入参校验与 KEY=VALUE 转换抽成纯函数（volumeCreateOptions），由单测
// 覆盖；引擎报错的业务化翻译见 volume_error.go。
package container

import (
	"fmt"
	"regexp"
	"strings"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// defaultVolumeDriver 未指定驱动时的默认值（与 `docker volume create` 一致）。
const defaultVolumeDriver = `local`

// volumeNamePattern Docker 卷名规则：字母或数字开头，允许 _ . -，最长 255。
var volumeNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,254}$`)

// VolumeCreateInput 创建卷入参。
type VolumeCreateInput struct {
	Name    string              `json:"name"`    // 卷名（必填，唯一）
	Driver  string              `json:"driver"`  // 驱动（默认 local）
	Options []ContainerCreateKV `json:"options"` // 驱动选项（KEY=VALUE）
	Labels  []ContainerCreateKV `json:"labels"`  // 标签（KEY=VALUE）
}

// VolumeCreateResult 创建卷结果。
type VolumeCreateResult struct {
	Name       string `json:"name"`       // 卷名
	Driver     string `json:"driver"`     // 实际使用的驱动
	Mountpoint string `json:"mountpoint"` // 宿主机挂载点
}

// volumeCreateOptions 校验入参并归一化（纯函数，便于单测）。
func volumeCreateOptions(in *VolumeCreateInput) (string, string, map[string]string, error) {
	if in == nil {
		return ``, ``, nil, fmt.Errorf(`请求参数不能为空`)
	}
	name := strings.TrimSpace(in.Name)
	if strings.Compare(name, ``) == 0 {
		return ``, ``, nil, fmt.Errorf(`卷名不能为空`)
	}
	if !volumeNamePattern.MatchString(name) {
		return ``, ``, nil, fmt.Errorf(
			`卷名只能包含字母、数字、下划线、点与短横线，并以字母或数字开头（最长 255 字符）`)
	}
	driver := strings.TrimSpace(in.Driver)
	if strings.Compare(driver, ``) == 0 {
		driver = defaultVolumeDriver
	}
	return name, driver, kvToMap(in.Options), nil
}

// CreateVolume 在默认引擎上创建命名卷。
//
// 引擎对「同名创建」是幂等返回已有卷（不报错），用户会误以为新建成功，
// 因此这里先用 inspect 做一次重名前置校验。
func (s *Service) CreateVolume(in *VolumeCreateInput) (*VolumeCreateResult, error) {
	return s.CreateVolumeAt(``, in)
}

// CreateVolumeAt 在指定引擎端点上创建命名卷；endpoint 为空时使用默认引擎。
func (s *Service) CreateVolumeAt(endpoint string, in *VolumeCreateInput) (*VolumeCreateResult, error) {
	name, driver, opts, err := volumeCreateOptions(in)
	if err != nil {
		return nil, berrors.New(berrors.CodeInvalidInput, err.Error())
	}
	ctx, cancel := withTimeout(actionTimeout)
	defer cancel()
	target, err := resolveEngineTarget(endpoint)
	if err != nil {
		return nil, err
	}
	cli, err := target.client()
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()
	if _, err := cli.VolumeInspect(ctx, name, client.VolumeInspectOptions{}); err == nil {
		return nil, berrors.New(berrors.CodeDockerVolumeNameConflict,
			`卷 `+name+` 已存在，请换一个卷名或先删除同名卷`)
	} else if !errdefs.IsNotFound(err) {
		// 探测失败（引擎侧异常）不阻断：创建本身仍可能成功，失败会在下一步报出来
		logger.Warn(`创建卷前重名校验失败，继续尝试创建`, zap.String(`name`, name), zap.Error(err))
	}
	res, err := cli.VolumeCreate(ctx, client.VolumeCreateOptions{
		Name:       name,
		Driver:     driver,
		DriverOpts: opts,
		Labels:     kvToMap(in.Labels),
	})
	if err != nil {
		logger.Error(`创建卷失败`, zap.String(`name`, name), zap.String(`driver`, driver), zap.Error(err))
		return nil, classifyVolumeError(err)
	}
	logger.Info(`创建卷成功`,
		zap.String(`name`, res.Volume.Name), zap.String(`driver`, res.Volume.Driver))
	s.InvalidateInfo()
	return &VolumeCreateResult{
		Name:       res.Volume.Name,
		Driver:     res.Volume.Driver,
		Mountpoint: res.Volume.Mountpoint,
	}, nil
}

// RemoveVolume 删除卷（force=false 时被容器占用的卷由引擎拒绝）。
func (s *Service) RemoveVolume(name string, force bool) error {
	return s.RemoveVolumeAt(``, name, force)
}

// RemoveVolumeAt 删除指定引擎端点上的卷；聚合列表按行 endpoint 路由。
func (s *Service) RemoveVolumeAt(endpoint, name string, force bool) error {
	name = strings.TrimSpace(name)
	if strings.Compare(name, ``) == 0 {
		return berrors.New(berrors.CodeInvalidInput, `卷名不能为空`)
	}
	ctx, cancel := withTimeout(actionTimeout)
	defer cancel()
	target, err := resolveEngineTarget(endpoint)
	if err != nil {
		return err
	}
	cli, err := target.client()
	if err != nil {
		return err
	}
	defer func() { _ = cli.Close() }()
	if _, err := cli.VolumeRemove(ctx, name, client.VolumeRemoveOptions{Force: force}); err != nil {
		logger.Error(`删除卷失败`, zap.String(`name`, name), zap.Bool(`force`, force), zap.Error(err))
		return classifyVolumeError(err)
	}
	logger.Info(`删除卷成功`, zap.String(`name`, name), zap.Bool(`force`, force))
	s.InvalidateInfo()
	return nil
}

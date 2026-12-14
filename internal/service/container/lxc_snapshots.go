// lxc_snapshots.go LXC 快照管理（lxc-snapshot 命令封装）。
//
// LXC 快照是容器 rootfs 的完整副本，存放在 /var/lib/lxc/<name>/snaps 下。
// 创建 / 恢复 / 删除都要求容器停止；这里对运行中的容器做短暂 stop → 操作
// → start，与 PVE 的“快照期间短暂停机”行为一致，并在失败时把原始命令
// 输出带回，避免用户只看到“操作失败”。
package container

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
)

var lxcSnapshotNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,62}$`)

const lxcSnapshotCommandTimeout = 2 * time.Minute

// ListLXCSnapshots 列出容器快照；容器无需停止。
func (s *Service) ListLXCSnapshots(container string) ([]containerdata.LXCSnapshot, error) {
	name, err := validateLXCSnapshotContainer(container)
	if err != nil {
		return nil, err
	}
	output, err := runLXCSnapshotCommand(`-n`, name, `-L`, `-C`)
	if err != nil {
		return nil, fmt.Errorf(`读取 LXC 快照失败: %w（%s）`, err, strings.TrimSpace(output))
	}
	text := strings.TrimSpace(output)
	if text == `` || strings.EqualFold(text, `No snapshots`) {
		return []containerdata.LXCSnapshot{}, nil
	}
	return parseLXCSnapshotList(text), nil
}

// CreateLXCSnapshot 创建快照；运行中的容器会短暂停机，成功后恢复运行。
func (s *Service) CreateLXCSnapshot(container string) (containerdata.LXCSnapshot, error) {
	name, err := validateLXCSnapshotContainer(container)
	if err != nil {
		return containerdata.LXCSnapshot{}, err
	}
	var snapshotName string
	if err := withStoppedLXCContainer(name, func() error {
		output, err := runLXCSnapshotCommand(`-n`, name)
		if err != nil {
			return fmt.Errorf(`创建 LXC 快照失败: %w（%s）`, err, strings.TrimSpace(output))
		}
		fields := strings.Fields(strings.TrimSpace(output))
		if len(fields) > 0 {
			snapshotName = fields[0]
		}
		return nil
	}); err != nil {
		return containerdata.LXCSnapshot{}, err
	}
	if snapshotName == `` {
		// 命令成功但无输出（部分版本静默）：回读列表取最后一条。
		if list, err := s.ListLXCSnapshots(name); err == nil && len(list) > 0 {
			snapshotName = list[len(list)-1].Name
		}
	}
	created := time.Now().Format(`2006:01:02 15:04:05`)
	return containerdata.LXCSnapshot{Name: snapshotName, CreatedAt: created}, nil
}

// RestoreLXCSnapshot 恢复快照；当前容器内容会被快照覆盖，调用方必须二次确认。
func (s *Service) RestoreLXCSnapshot(container, snapshot string) error {
	name, snapshotName, err := validateSnapshotTarget(container, snapshot)
	if err != nil {
		return err
	}
	return withStoppedLXCContainer(name, func() error {
		output, err := runLXCSnapshotCommand(`-n`, name, `-r`, snapshotName)
		if err != nil {
			return fmt.Errorf(`恢复 LXC 快照失败: %w（%s）`, err, strings.TrimSpace(output))
		}
		return nil
	})
}

// DeleteLXCSnapshot 删除快照。
func (s *Service) DeleteLXCSnapshot(container, snapshot string) error {
	name, snapshotName, err := validateSnapshotTarget(container, snapshot)
	if err != nil {
		return err
	}
	return withStoppedLXCContainer(name, func() error {
		output, err := runLXCSnapshotCommand(`-n`, name, `-d`, snapshotName)
		if err != nil {
			return fmt.Errorf(`删除 LXC 快照失败: %w（%s）`, err, strings.TrimSpace(output))
		}
		return nil
	})
}

func validateLXCSnapshotContainer(container string) (string, error) {
	name := strings.TrimSpace(container)
	if !lxcSnapshotNamePattern.MatchString(name) {
		return ``, errors.New(`容器名不合法`)
	}
	return name, nil
}

func validateSnapshotTarget(container, snapshot string) (string, string, error) {
	name, err := validateLXCSnapshotContainer(container)
	if err != nil {
		return ``, ``, err
	}
	clean := strings.TrimSpace(snapshot)
	if !lxcSnapshotNamePattern.MatchString(clean) {
		return ``, ``, errors.New(`快照名不合法`)
	}
	return name, clean, nil
}

// withStoppedLXCContainer 运行中先停机，操作后恢复启动；停机失败不执行操作。
func withStoppedLXCContainer(name string, action func() error) error {
	running, err := lxcContainerRunning(name)
	if err != nil {
		return err
	}
	if running {
		if output, err := runLXCCommand(`lxc-stop`, `-n`, name, `-t`, `30`); err != nil {
			return fmt.Errorf(`停止容器失败: %w（%s）`, err, strings.TrimSpace(output))
		}
	}
	actionErr := action()
	if running {
		if output, err := runLXCCommand(`lxc-start`, `-n`, name, `-d`); err != nil {
			startErr := fmt.Errorf(`快照操作后启动容器失败: %w（%s）`, err, strings.TrimSpace(output))
			if actionErr != nil {
				return errors.Join(actionErr, startErr)
			}
			return startErr
		}
	}
	return actionErr
}

func lxcContainerRunning(name string) (bool, error) {
	output, err := runLXCCommand(`lxc-info`, `-n`, name, `-s`)
	if err != nil {
		return false, fmt.Errorf(`读取容器状态失败: %w（%s）`, err, strings.TrimSpace(output))
	}
	return strings.Contains(strings.ToUpper(output), `RUNNING`), nil
}

func runLXCSnapshotCommand(args ...string) (string, error) {
	return runLXCCommand(`lxc-snapshot`, args...)
}

func runLXCCommand(binary string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), lxcSnapshotCommandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...) // #nosec G204 -- binary 仅来自本文件固定 lxc-snapshot 命令，容器名与快照名已做白名单校验
	output, err := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		return string(output), fmt.Errorf(`命令超时`)
	}
	return string(output), err
}

// parseLXCSnapshotList 解析 lxc-snapshot -L -C 输出。
func parseLXCSnapshotList(text string) []containerdata.LXCSnapshot {
	result := make([]containerdata.LXCSnapshot, 0)
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == `` || strings.EqualFold(line, `No snapshots`) {
			continue
		}
		fields := strings.Fields(line)
		snapshot := containerdata.LXCSnapshot{Name: fields[0]}
		if len(fields) > 1 {
			created := strings.TrimSpace(strings.TrimPrefix(line, fields[0]))
			// lxc-snapshot 的输出会带上快照目录：snap0 (/var/lib/lxc/x/snaps) 2026:...
			if strings.HasPrefix(created, `(`) {
				if index := strings.Index(created, `)`); index >= 0 {
					created = strings.TrimSpace(created[index+1:])
				}
			}
			snapshot.CreatedAt = created
		}
		result = append(result, snapshot)
	}
	return result
}

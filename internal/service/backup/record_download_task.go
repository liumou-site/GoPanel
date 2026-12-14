// record_download_task.go 备份包下载的后台任务化。
//
// 为什么任务化：远端对象存储（COS / S3 等）的备份包动辄几百 MB，原来的
// 「下载接口先拉回本地再流式返回」在拉取期间既没有进度，也占着一条
// HTTP 请求；网络抖动时整次拉取作废还要重头再来。改为后台任务：接口立即
// 返回任务 ID，拉取进度实时可见，包落任务产物目录（保留 24 小时），
// 任务完成后从任务中心 / 进度弹窗凭票据下载。
package backup

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liumou178/GoPanel/internal/service/taskartifact"
)

// CopyRecordTo 把备份包写到 dst（本地账号复制文件；远端账号直接拉取，
// 不经下载缓存目录中转）。校验口径与 materializeRecord 一致：
// 记录必须成功且有包文件名。
func (s *Service) CopyRecordTo(rec *backupdata.BackupRecord, dst string) error {
	if strings.Compare(rec.Status, backupdata.StatusSuccess) != 0 {
		return ErrRecordNotSuccess
	}
	if strings.Compare(rec.FileName, ``) == 0 {
		return ErrManifestInvalid
	}
	acc, err := s.accounts.GetBy(rec.AccountId)
	if err != nil {
		return err
	}
	key := objectKey(rec.TargetType, rec.TargetName, rec.FileName)
	if acc.IsLocal() {
		src := localRecordPath(acc, rec)
		in, openErr := os.Open(src) // #nosec G304 -- src 由面板备份目录与记录字段拼出，非用户输入
		if openErr != nil {
			return openErr
		}
		defer func() { _ = in.Close() }()
		out, createErr := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) // #nosec G304 -- dst 由 taskartifact.CreateFriendly 生成
		if createErr != nil {
			return createErr
		}
		if _, err = io.Copy(out, in); err != nil {
			_ = out.Close()
			return err
		}
		return out.Close()
	}
	st, err := NewStorage(acc)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), uploadTimeout)
	defer cancel()
	return st.Get(ctx, key, dst)
}

// RecordDownloadTask 创建「下载备份包」后台任务，立即返回任务 ID。
// 记录存在性与状态在创建任务前同步核对（秒级），失败的请求直接报错。
func (s *Service) RecordDownloadTask(id uint) (string, error) {
	rec, err := s.RecordDetail(id)
	if err != nil {
		return ``, err
	}
	if strings.Compare(rec.Status, backupdata.StatusSuccess) != 0 {
		return ``, ErrRecordNotSuccess
	}
	if strings.Compare(rec.FileName, ``) == 0 {
		return ``, ErrManifestInvalid
	}
	display := fmt.Sprintf(`下载备份包 [%s]`, rec.FileName)
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeBackup,
		Operate:      taskdata.OperateDownload,
		Name:         display,
		ResourceUuid: fmt.Sprintf(`backup-download-%d`, id),
	}, tasksvc.Step{Name: `获取备份包`, Fn: func(ctx context.Context, r *tasksvc.Runner) error {
		latest, err := s.RecordDetail(id)
		if err != nil {
			return err
		}
		artifact, err := taskartifact.CreateFriendly(r.TaskID(), latest.FileName)
		if err != nil {
			return err
		}
		if err := s.CopyRecordTo(latest, artifact); err != nil {
			_ = taskartifact.RemovePath(artifact)
			return err
		}
		info, statErr := os.Stat(artifact)
		if statErr != nil {
			_ = taskartifact.RemovePath(artifact)
			return fmt.Errorf(`读取备份包失败: %v`, statErr)
		}
		if err := taskartifact.FinalizePath(artifact); err != nil {
			_ = taskartifact.RemovePath(artifact)
			return err
		}
		r.SetArtifactPath(artifact)
		r.SetResult(`备份包 %s 已就绪（%s），保留 24 小时，可在任务中心下载`,
			filepath.Base(artifact), humanBackupBytes(info.Size()))
		return nil
	}})
}

// humanBackupBytes 字节数的可读展示（下载任务结果用）。
func humanBackupBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf(`%d B`, n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf(`%.1f %cB`, float64(n)/float64(div), `KMGTPE`[exp])
}

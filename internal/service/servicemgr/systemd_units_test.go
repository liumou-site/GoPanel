package servicemgr

import (
	"errors"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

func TestParseSystemdUnitsMergesLoadedAndUnitFiles(t *testing.T) {
	list := `● nginx.service loaded failed failed A high performance web server
cron.service loaded active running Regular background program processing daemon
`
	files := `nginx.service enabled enabled
cron.service static static
redis-server.service disabled disabled
getty@.service disabled disabled
`
	units := parseSystemdUnits(list, files)
	if len(units) != 4 {
		t.Fatalf("unit 数量 = %d, 期望 4", len(units))
	}
	byName := make(map[string]int, len(units))
	for i, unit := range units {
		byName[unit.Name] = i
	}
	nginx := units[byName[`nginx.service`]]
	if !nginx.Failed || !nginx.Enabled {
		t.Fatalf("失败单元解析错误: %+v", nginx)
	}
	cron := units[byName[`cron.service`]]
	if !cron.Running || strings.Compare(cron.UnitFileState, `static`) != 0 {
		t.Fatalf("运行单元解析错误: %+v", cron)
	}
	redis := units[byName[`redis-server.service`]]
	if strings.Compare(redis.LoadState, `not-loaded`) != 0 || strings.Compare(redis.Description, `redis-server.service`) != 0 {
		t.Fatalf("未加载 unit file 解析错误: %+v", redis)
	}
	if getty := units[byName[`getty@.service`]]; getty.Actionable {
		t.Fatalf("模板 unit 不应可操作: %+v", getty)
	}
}

func TestSystemdUnitNameValidation(t *testing.T) {
	s := newTestService(&execRecorder{}, true)
	for _, name := range []string{
		`nginx.service;rm -rf /`,
		`nginx`,
		`../nginx.service`,
		`nginx@.service`,
	} {
		if _, err := s.SystemdAction(name, `start`); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("%q 应被拒绝: %v", name, err)
		}
	}
	if _, err := s.SystemdAction(`nginx.service`, `reboot`); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("非白名单操作应被拒绝: %v", err)
	}
}

func TestSystemdDetailIncludesStatusAndLogs(t *testing.T) {
	rec := &execRecorder{results: []gcsexec.Result{
		{Output: "Id=nginx.service\nDescription=NGINX\nLoadState=loaded\nActiveState=failed\nSubState=failed\nUnitFileState=enabled\nMainPID=0\nResult=exit-code\nExecMainStatus=1\nExecStart={ path=/usr/sbin/nginx }\n"},
		{Output: "Active: failed (Result: exit-code)\nProcess: 1 ExecStartPre=/usr/sbin/nginx -t (code=exited, status=1)"},
		{Output: "nginx: [emerg] invalid configuration"},
	}}
	s := newTestService(rec, true)
	detail, err := s.SystemdDetail(`nginx.service`)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Unit == nil || !detail.Unit.Failed {
		t.Fatalf("详情状态错误: %+v", detail.Unit)
	}
	if strings.Compare(detail.Result, `exit-code`) != 0 || detail.ExecMainStatus != 1 {
		t.Fatalf("退出原因错误: %+v", detail)
	}
	if !strings.Contains(detail.StatusText, `Active: failed`) || !strings.Contains(detail.Logs, `invalid configuration`) {
		t.Fatalf("status / 日志输出未返回: %+v", detail)
	}
}

func TestSystemdDetailRejectsTemplateUnit(t *testing.T) {
	s := newTestService(&execRecorder{}, true)
	if _, err := s.SystemdDetail(`getty@.service`); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("模板 unit 详情应被拒绝: %v", err)
	}
}

func TestSystemdActionRunsAndReturnsLatestState(t *testing.T) {
	rec := &execRecorder{results: []gcsexec.Result{
		{Output: "LoadState=loaded\nActiveState=inactive\nSubState=dead\n"},
		{Output: ""},
		{Output: "Id=nginx.service\nDescription=NGINX\nLoadState=loaded\nActiveState=active\nSubState=running\nUnitFileState=enabled\n"},
	}}
	s := newTestService(rec, true)
	res, err := s.SystemdAction(`nginx.service`, `start`)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status == nil || !res.Status.Running || !res.Status.Enabled {
		t.Fatalf("操作后状态错误: %+v", res.Status)
	}
	if len(rec.calls) != 3 || strings.Compare(strings.Join(rec.calls[1], ` `), `systemctl start nginx.service`) != 0 {
		t.Fatalf("systemctl 调用顺序错误: %+v", rec.calls)
	}
}

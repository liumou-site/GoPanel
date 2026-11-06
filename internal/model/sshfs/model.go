// Package sshfs SSHFS 挂载配置域的持久化模型。
//
// 挂载配置落库（面板形态，区别于 sshfs-go 独立部署的 JSON 文件）；
// 执行能力全部来自 SDK（cnb.cool/liuyi178/sshfs-go/sdk），本模型只承载
// 「配置 + 运行状态 + 原因」——挂载列表展示的 Status / Reason 即这里的落库值。
package sshfs

// 挂载状态取值
const (
	// StatusMounted 已挂载（挂载点当前生效）
	StatusMounted = `mounted`
	// StatusUnmounted 未挂载（含开机检查不过被跳过的场景，原因见 Reason）
	StatusUnmounted = `unmounted`
)

// Mount 一条 SSHFS 挂载配置及其最近一次检查 / 挂载的状态。
type Mount struct {
	Id         uint   `gorm:"primaryKey;column:id" json:"id"`
	Name       string `gorm:"column:name;size:120;not null" json:"name"`               // 显示名
	Host       string `gorm:"column:host;size:255;not null" json:"host"`               // 远程主机（IP / 域名）
	Port       int    `gorm:"column:port" json:"port"`                                 // SSH 端口（0 = 22）
	User       string `gorm:"column:user;size:64" json:"user"`                         // 登录用户（空 = 当前用户）
	AuthMode   string `gorm:"column:auth_mode;size:16" json:"auth_mode"`               // 认证方式：空=免密 / key / password
	KeyPath    string `gorm:"column:key_path;size:255" json:"key_path"`                // 私钥文件路径（免密场景留空）
	Password   string `gorm:"column:password;size:1024" json:"-" xml:"-"`              // SSH 密码（密文，见 secret.ContextSSHFSMountCredential）
	RemoteDir  string `gorm:"column:remote_dir;size:255;not null" json:"remote_dir"`   // 远程目录（绝对路径）
	MountPoint string `gorm:"column:mount_point;size:255;not null" json:"mount_point"` // 本地挂载点（绝对路径）
	Options    string `gorm:"column:options;size:512" json:"options"`                  // 额外 sshfs -o 参数（空格分隔）
	AutoMount  bool   `gorm:"column:auto_mount" json:"auto_mount"`                     // 开机自动挂载（面板启动后自动检查并按需挂载）
	Enabled    bool   `gorm:"column:enabled" json:"enabled"`                           // 是否启用（停用的配置不参与开机检查）
	// ---- 运行状态（服务维护，配置接口忽略） ----
	Status    string `gorm:"column:status;size:16" json:"status"`   // mounted / unmounted
	Reason    string `gorm:"column:reason;size:1024" json:"reason"` // 最近一次检查 / 挂载的结论（列表展示）
	CheckedAt int64  `gorm:"column:checked_at" json:"checked_at"`   // 最近检查时间（Unix 秒）
	MountedAt int64  `gorm:"column:mounted_at" json:"mounted_at"`   // 最近成功挂载时间（Unix 秒）
	Created   uint   `gorm:"column:created" json:"created"`         // 创建时间（Unix 秒）
	Updated   uint   `gorm:"column:updated" json:"updated"`         // 更新时间（Unix 秒）
}

// TableName 表名
func (Mount) TableName() string { return `sshfs_mount` }

// UpsertRequest 创建 / 更新挂载配置的请求体（状态字段由服务维护）。
type UpsertRequest struct {
	Name       string   `json:"name"`
	Host       string   `json:"host"`
	Port       int      `json:"port"`
	User       string   `json:"user"`
	AuthMode   string   `json:"auth_mode"`
	KeyPath    string   `json:"key_path"`
	Password   string   `json:"password"`
	RemoteDir  string   `json:"remote_dir"`
	MountPoint string   `json:"mount_point"`
	Options    []string `json:"options"`
	AutoMount  bool     `json:"auto_mount"`
	Enabled    bool     `json:"enabled"`
}

// MountListResult 挂载列表响应。
type MountListResult struct {
	List  []*Mount `json:"list"`
	Total int      `json:"total"`
}

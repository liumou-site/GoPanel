// sections.go 资产分区定义：分区表、引用关系与幂等键。
package assetpack

import (
	"cnb.cool/liumou178/GoPanel/internal/model/assetpack"
	bastion "cnb.cool/liumou178/GoPanel/internal/model/bastion"
	certificate "cnb.cool/liumou178/GoPanel/internal/model/certificate"
	database "cnb.cool/liumou178/GoPanel/internal/model/database"
	dnsaccount "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"
	proxy "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	upstream "cnb.cool/liumou178/GoPanel/internal/model/upstream"
)

// refSpec 描述一个引用字段（Go 字段名 → 目标分区键）。
type refSpec struct {
	field  string // 引用字段的 Go 字段名
	target string // 被引用资产的分区键
}

// identitySpec 分区的幂等键。
//
// 两套表示并存：GORM 的 OnConflict 要列名，判断「库里是否已有这条记录」
// 要按字段取值拼键，两者无法互推。
type identitySpec struct {
	cols   []string // 冲突列名
	fields []string // 对应 Go 字段名
}

// section 描述一个资产分区。
type section struct {
	key  string             // 分区键（表名）
	seed func() interface{} // 构造 *[]*T
	refs []refSpec
	id   identitySpec
}

// uuidIdentity 普通资产表以 uuid 为幂等键。
var uuidIdentity = identitySpec{
	cols:   []string{`uuid`},
	fields: []string{`Uuid`},
}

// nodeBindIdentity 上游节点绑定表没有 uuid，幂等键是（上游, 节点）组合。
var nodeBindIdentity = identitySpec{
	cols:   []string{`upstream_uuid`, `node_uuid`},
	fields: []string{`UpstreamUuid`, `NodeUuid`},
}

// sections 按被依赖在前的顺序排列（保证导入时先建被引用资产）。
func sections() []section {
	return []section{
		{
			key:  assetpack.SectionDNSAccount,
			seed: func() interface{} { return &[]*dnsaccount.Account{} },
			id:   uuidIdentity,
		},
		{
			key:  assetpack.SectionCertificate,
			seed: func() interface{} { return &[]*certificate.Certificate{} },
			refs: []refSpec{{`DNSAccountUuid`, assetpack.SectionDNSAccount}},
			id:   uuidIdentity,
		},
		{
			key:  assetpack.SectionUpstreamNode,
			seed: func() interface{} { return &[]*upstream.Node{} },
			id:   uuidIdentity,
		},
		{
			key:  assetpack.SectionUpstream,
			seed: func() interface{} { return &[]*upstream.Upstream{} },
			id:   uuidIdentity,
		},
		{
			key:  assetpack.SectionUpstreamNodeBind,
			seed: func() interface{} { return &[]*upstream.NodeBind{} },
			refs: []refSpec{
				{`NodeUuid`, assetpack.SectionUpstreamNode},
				{`UpstreamUuid`, assetpack.SectionUpstream},
			},
			id: nodeBindIdentity,
		},
		{
			key:  assetpack.SectionReverseProxy,
			seed: func() interface{} { return &[]*proxy.ReverseProxy{} },
			refs: []refSpec{
				{`SslCertUuid`, assetpack.SectionCertificate},
				{`UpstreamUuid`, assetpack.SectionUpstream},
				{`ParentUuid`, assetpack.SectionReverseProxy},
			},
			id: uuidIdentity,
		},
		{
			key:  assetpack.SectionHostGroup,
			seed: func() interface{} { return &[]*bastion.HostGroup{} },
			id:   uuidIdentity,
		},
		{
			key:  assetpack.SectionHost,
			seed: func() interface{} { return &[]*bastion.Host{} },
			refs: []refSpec{{`GroupUuid`, assetpack.SectionHostGroup}},
			id:   uuidIdentity,
		},
		{
			key:  assetpack.SectionDatabase,
			seed: func() interface{} { return &[]*database.Database{} },
			id:   uuidIdentity,
		},
		{
			key:  assetpack.SectionDatabaseUser,
			seed: func() interface{} { return &[]*database.DatabaseUser{} },
			refs: []refSpec{{`InstanceUuid`, assetpack.SectionDatabase}},
			id:   uuidIdentity,
		},
		{
			key:  assetpack.SectionDatabaseGrant,
			seed: func() interface{} { return &[]*database.DatabaseGrant{} },
			refs: dbUserRefs(),
			id:   uuidIdentity,
		},
		{
			key:  assetpack.SectionDatabaseMysql,
			seed: func() interface{} { return &[]*database.DatabaseMysql{} },
			refs: dbUserRefs(),
			id:   uuidIdentity,
		},
		{
			key:  assetpack.SectionDatabasePg,
			seed: func() interface{} { return &[]*database.DatabasePostgresql{} },
			refs: dbUserRefs(),
			id:   uuidIdentity,
		},
		{
			key:  assetpack.SectionDatabaseMongo,
			seed: func() interface{} { return &[]*database.DatabaseMongodb{} },
			refs: dbUserRefs(),
			id:   uuidIdentity,
		},
	}
}

// dbUserRefs 库级资产（库 / 授权 / 各类实例）共同引用实例与用户。
func dbUserRefs() []refSpec {
	return []refSpec{
		{`InstanceUuid`, assetpack.SectionDatabase},
		{`UserUuid`, assetpack.SectionDatabaseUser},
	}
}

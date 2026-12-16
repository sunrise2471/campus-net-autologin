"""面板无障碍验收用的五层诊断 mock 数据（从主脚本拆出，守 20KB 提交闸）。"""

DIAGNOSIS = {"layers": [
    dict(id=i, name=n, status=s, evidence=e, action=a) for
    i, n, s, e, a in [
        ("link", "链路", "ok", "172.29.153.208", ""),
        ("local", "本机", "ok", "绑定与 DNS 正常", ""),
        ("auth", "认证", "ok", "23ykyang", ""),
        ("egress", "出口", "abnormal", "出口受限", "等待恢复"),
        ("service", "服务", "unknown", "未配置服务探针", ""),
    ]
]}

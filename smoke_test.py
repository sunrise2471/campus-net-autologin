"""keeper.py 单元冒烟测试：不联网、不改状态。python -I smoke_test.py"""
import importlib.util

spec = importlib.util.spec_from_file_location("keeper", "keeper.py")
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)

# 1) 配置钳制
assert m.clamp(0, 1, 300, "x") == 1
assert m.clamp(999, 1, 300, "x") == 300
assert m.clamp(3, 1, 300, "x") == 3

# 2) 登录响应解析：JSON 成功/拒绝/文本标记/在线/空响应
f = m.Keeper.parse_login
assert f('{"ret_code":"0","msg":"ok"}') == (True, "")
assert f('{"ret_code":"1","msg":"password error"}') == (False, "password error")
assert f("login_ok") == (True, "")
assert f('{"msg":"您已在线"}') == (True, "")
assert f("") == (False, "空响应")
assert f("random text") == (False, "random text")

# 3) userflux HTML 表格解析
html = "<table><tr><td>a:</td><td>1</td></tr><tr><td>b:</td><td>2</td></tr></table>"
rows = m.re.findall(r"<tr[^>]*>\s*<td[^>]*>(.*?)</td>\s*<td[^>]*>(.*?)</td>\s*</tr>", html, m.re.S)
data = {m.re.sub(r"<[^>]+>", "", k).replace(":", "").strip(): v.strip() for k, v in rows}
assert data == {"a": "1", "b": "2"}, data

# 4) 表单组装
k = m.Keeper.__new__(m.Keeper)
k.cfg = dict(m.DEFAULTS)
k.form = {**m.FORM_BASE, "userName": "u", "pwd": "p", **m.load_form_extras()}
assert k.form["opr"] == "pwdLogin" and k.form["userName"] == "u"
print("SMOKE-OK")
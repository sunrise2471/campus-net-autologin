package keeper

// 「错账号自动纠正」开关（2026-12-10 事故）与其状态文案。
//
// 为什么需要这个开关：自动纠正是**破坏性**动作——它会注销旧会话再重登。
// 而它的触发前提（门户在线账号 ≠ 配置账号）在多设备场景下**不成立**：
// 另一台设备用别的账号登录同一出口时，归属读数会变，纠正就会去注销别人
// 正在用的会话。
//
// 真机事故（2026-12-10）：自动纠正连续切号 27 次把账号撞进门户反暴力
// 冻结；冻结是**账号级**的 → 电脑与手机一起断网，两边都以为是密码错了。
//
// 默认关 = 守护不主动动网络。归属不符时只报状态，用户要纠正请在面板点
// 「切换账号」（手动切换不受本开关限制——那是用户显式意图）。

// SetAutoAccountCorrect 切换「错账号自动纠正」（面板/托盘写，Tick 读——
// 原子交接）。
func (d *Daemon) SetAutoAccountCorrect(on bool) { d.autoAccountCorrect.Store(on) }

// AutoAccountCorrectOn 当前「错账号自动纠正」开关状态（快照/面板回显）。
func (d *Daemon) AutoAccountCorrectOn() bool { return d.autoAccountCorrect.Load() }

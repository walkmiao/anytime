# KC521B web 密码规则反馈修正

## 修正内容

- Telnet 改密不再只匹配固定 `New password:`，兼容 New UNIX password、Retype 和现场 Enter the new password + minimum/maximum + 大小写数字组合提示。
- 从提示中提取最小/最大长度及组合要求，返回明确中文提示（例如5–8字符、同时包含大小写字母和数字、请重新输入）。不传回设备原始输出、密码回显或shadow。
- 设备已在首个提示给出规则且新密码不满足时，不发送新密码；重复提示/拒绝也返回规则错误。不会自动重新尝试。
- ChangePasswd 先后读取root状态，确认哈希发生变化，不只依靠命令结束marker宣称成功。shadow读取使用换行marker，避免误识别命令回显中的marker。
- 移除Telnet原始接收数据、含shadow的命令日志，以及错误中打印密码的路径；读取有socket deadline和响应大小限制，EOF不冒充匹配成功。
- 修正 finishHistoryWithError：历史更新成功不能吞掉原改密错误，否则任务会错误统计成功。规则不满足会记录失败、暂停后续设备，并提醒重新输入和避免重复选择已成功设备。
- 失败历史也提前加密保存本次尝试的新值。页面明确区分成功的新密码与失败/进行中的尝试设置值，不代表后者已生效。
- web批量弹窗在任务运行时保持打开并查询任务结果，失败直接显示规则、清空密码并允许重新输入；运行中禁止重复提交。查询超时或网络失败只提示人工核对，不重新创建任务。新密码输入改为password，不自动trim。

本地基础校验为5–128个可打印ASCII字符；实际要求以每台设备返回值为准，不把8位上限强行应用到所有固件。原项目持久化/可选重启机制仍沿用原实现；kmanager新增的独立管理协议软重启、加密历史列表/主动揭示方案并未整体移入原项目。

## 验证

- `go test -mod=readonly -vet=off ./utils/ftp -run '^TestChangePasswdReportsDevicePolicy$' -count=1 -timeout=30s`通过，真实回环/pipe验证设备规则不满足时不发送候选新密码，并返回可操作提示。
- 嵌套模块`utils/password-manager`的service全包测试通过（临时数据库、回环Telnet），包括规则失败不被吞掉、只处理首台并暂停剩余、失败历史的尝试新值加密保存。修复了原测试跨分钟重用鉴定密码导致的偶发失败，仅测试在回滚前重新计算鉴定值，不改生产认证规则。
- 根CLI构建通过；CLI实际嵌入的 `app/web/index.html` 与独立 `web/index.html` 同步修正，新增app测试核对嵌入内容、两份页面一致性和模板解析。`utils/password-manager/scripts/test-password-policy-browser.cjs`使用静态真实HTML与模拟任务API，验证规则直接展示、弹窗不消失、密码清空后允许重新输入、不自动重复提交。不启动实际password.db或连接现场设备。
- `./utils/ftp`完整包测试存在既有`TestFTPServer_HandleFile`失败：缺少测试工作目录的`edit/port`。未为绕过测试而修改用户文件。未执行根项目全量测试或实体固件验收。
- 没有新增CSS；本轮未宣称原web页面的完整视觉验收通过。

原工作区已有README、docs及`utils/password-manager/data/password.db`改动，本轮未读取或覆盖其业务数据。本轮仅构建与隔离测试，未部署。

# AI 辅助开发与复核记录

## 从反例开始

Codex 辅助把维护流程拆解为停止调度、筛选、预留、等待和复核，采用 Kubernetes Go API 类型。先运行测试看到 Snapshot、Plan 等符号缺失，再实现函数。对共享一个名额的两个 Pod，直接为每个 Pod 读取同一个 status 数值会建议同时驱逐两个副本。改为在单轮局部预留，保持原输入不变。

## 真实调试记录

最初代码按 ownerReferences 第一项判断 DaemonSet。加入一个普通属主排在真正控制器之前的 Pod 后，TestControllerReference 实测失败。改用 Kubernetes 的 GetControllerOfNoCopy 查找 controller 标记，并给无控制器的 Pod 增加等待断言。

## 验证与取舍

额外构造旧 generation、选择器错误、同名标签跨命名空间和重叠 PDB。对优化方案先用完整对象比较结果，再用 Go benchmark 测时间与分配量。小规模组索引反而较慢，所以保留所有规模和三轮输出。

## 人工复核步骤

以下是可重复的验收步骤。自动测试已在本地运行，仓库所有者尚未签署人工验收。

1. 按示例改 observedGeneration，检查两个具体 Pod 的阻塞原因。
2. 交换 Pod 输入顺序，确认相同的候选和等待名单。
3. 在相同 Go 版本下运行基准，比较三组 ns/op 和 B/op 中位数。

## 补充测试记录

快照标识或磁盘标识为空白、时间戳为负数时拒绝生成候选。等于截止时间的快照仍保留，排序操作不修改调用方的原始顺序。

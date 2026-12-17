# 术语

**Cordon**　将节点标记为不可调度。

**PDB**　PodDisruptionBudget，约束自愿中断时允许损失的副本数。

**预算额度**　PDB 状态中的 disruptionsAllowed，本轮规划只能在此范围内预留。

**Drained**　当前快照内已没有待处理的普通 Pod。

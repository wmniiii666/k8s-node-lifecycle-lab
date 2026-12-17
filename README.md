# Kubernetes 节点维护与排空规划器

用 Go 读取 Node、Pod 和 policy/v1 的 PodDisruptionBudget 快照，为一次维护生成下一步计划。两个副本共享最后一个驱逐名额时，哪个可以先走？输出给出候选 Pod 和每个阻塞原因。

[实验记录](results/) · [测试与 AI 协作](AI_USAGE.md) · [术语](GLOSSARY.md) · [CI](.github/workflows/ci.yml)

![各档实验指标对比，详细样本与口径见下表](results/comparison.png)

## 数据流

```mermaid
flowchart LR
    A[Node / Pods / PDB] --> B{已停止调度}
    B -->|否| C[Cordon]
    B -->|是| D[过滤与稳定排序]
    D --> E[按命名空间索引预算]
    E --> F[匹配选择器和预留额度]
    F --> G[Evict / Wait / Drained]
```

## 运行

需要 Go 1.25 或更新版本。首次构建需要下载 Kubernetes 类型依赖。在仓库根目录执行。

```sh
go test -cover ./...
go run . examples/node.json
go test -bench BenchmarkPlanner -benchmem -benchtime=300ms -count=3 ./...
```

也可以在容器里跑相同示例。

```sh
docker build -t k8s-node-lifecycle-lab .
docker run --rm --read-only k8s-node-lifecycle-lab
```

## 例子 · 一份预算，两个副本

[快照](examples/node.json) 中两个 Pod 属于同一命名空间，匹配同一份 PDB，`status.disruptionsAllowed=1`。按命名空间和名称排序后得到以下结果。

```json
{
  "node": "gpu-lab-1",
  "resourceVersion": "102",
  "stage": "Evict",
  "evictions": ["demo/alpha"],
  "blocked": {"demo/beta": "disruption budget exhausted"}
}
```

修改 `observedGeneration` 为 2，两个 Pod 都会等待。把节点改回可调度则只返回 Cordon。快照必须显式提供 pods 和 budgets 数组。没有可处理工作负载时返回 Drained，守护进程和镜像 Pod 仍可能存在。

## 实验 · 每个 Pod 都要扫描所有预算吗

[Go 基准](benchmark_test.go) 构造每个命名空间 2 个 Pod、1 份预算的快照。对全部三组输入，测试先比较两条路径的完整结果。基线在固定的已排序场景内逐个扫描预算，索引实现还会执行实际规划中的过滤、排序和去重。两条路径都计入选择器转换和结果构造。

| Pod / PDB | 逐个扫描 | 按命名空间索引 | 观察 |
| ---: | ---: | ---: | --- |
| 20 / 10 | 24.10 μs | 28.98 μs | 小样本建表开销占主导 |
| 200 / 100 | 398.59 μs | 309.24 μs | 开始抵消建表成本 |
| 2,000 / 1,000 | 22.19 ms | 3.08 ms | 单次规划约快 7.21 倍 |

[三轮原始结果](results/benchmark.txt) 取 ns/op 的中位数。Windows amd64、Go 1.26.2、i5-12500H。最大一组中索引路径分配约 1.14 MB/op，扫描约 0.73 MB/op。若大量预算集中在同一命名空间，索引收益会缩小。基准没有包含 API 请求和真实 Pod 退出时间。

## 生命周期与边界

- 计划器只读快照，按轮次返回一个阶段。稳定排序使相同输入得到相同计划。一次规划内按匹配预算逐个扣减可用额度，跨轮次需要重新读取状态。
- 无属主、本地 emptyDir 或 hostPath、正在终止、选择器异常、预算重叠和状态过期均保守等待。按 controller 标记查找管理者，未向 API Server 确认管理者是否仍存在。默认假设快照完整，未模拟不健康 Pod 驱逐策略、并发控制器、卷拓扑及超时重试。
- 真正执行应调用 [Eviction API](https://kubernetes.io/docs/concepts/scheduling-eviction/api-eviction/)，由 API Server 重新判断 PDB，收到 429 后重新取快照。此工具没有集群客户端和删除权限。
- [磁盘快照保留策略](retention.go) 是独立的只读工具函数。按磁盘和时间保留最新 N 份，跳过固定保护与窗口内的快照。运行 `go test -run TestRetention -v` 检查边界。它不参与排空准入，不接入云厂商。


## 边界复测

快照标识或磁盘标识为空白、时间戳为负数时拒绝生成候选。等于截止时间的快照仍保留，排序操作不修改调用方的原始顺序。

## 权利说明

© 2026 wmniiii666。保留所有权利。依赖项遵循各自的许可条款。

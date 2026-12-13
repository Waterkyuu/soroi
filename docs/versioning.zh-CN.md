# 版本管理与升级迁移

[English](versioning.en-US.md)

升级缓存读取 API 时，需要保留应用对缓存缺失和有效零值的判断。例如，库存为零表示售罄，缓存缺失则表示当前没有库存数据。

## 缓存读取 API 迁移

先检查项目 `go.mod` 中的 `github.com/Waterkyuu/soroi` 版本。以下示例使用从 `v0.4.0-alpha.0.2` 开始提供的读取方式。

| 读取目标 | `v0.3.2` 和 `v0.4.0-alpha.0.1` | `v0.4.0-alpha.0.2` 和 `v0.4.0-alpha.0.3` |
| --- | --- | --- |
| 值和可用标志 | 从 `Get[V]` 返回的快照读取 `Data` 和 `HasData` | `value, ok := soroi.Get[V](client, key)` |
| 完整快照 | `soroi.Get[V](client, key)` | `soroi.GetState[V](client, key)` |

示例只写入 `stock:retro`，再读取两款商品。两次读取的数量都是零。只有 `ok` 为真时才能把零展示为售罄，`stock:runner` 的库存仍然未知。

```go
client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
defer client.Close()
if err := soroi.Set(client, "stock:retro", 0); err != nil {
	panic(err)
}
for _, key := range []string{"stock:retro", "stock:runner"} {
	n, ok := soroi.Get[int](client, key)
	fmt.Println(key, n, ok)
}
```

如果旧代码从 `Get` 的结果中读取快照字段，改用 `GetState`。这样页面在 `Fetching` 为真时仍能展示原来的库存，还能单独提示刷新错误。

```go
state := soroi.GetState[int](client, "stock:retro")
fmt.Println(state.HasData, state.Fetching, state.Err)
```

```text
stock:retro 0 true
stock:runner 0 false
true false <nil>
```

<details>
<summary>完整示例 · main.go</summary>

```go
package main

import (
	"fmt"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main compares the value and snapshot APIs for a sold-out item.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()
	if err := soroi.Set(client, "stock:retro", 0); err != nil {
		panic(err)
	}
	for _, key := range []string{"stock:retro", "stock:runner"} {
		n, ok := soroi.Get[int](client, key)
		fmt.Println(key, n, ok)
	}

	state := soroi.GetState[int](client, "stock:retro")
	fmt.Println(state.HasData, state.Fetching, state.Err)
}
```

</details>

如果项目仍使用 `v0.3.2`，将完整示例中从 `for` 循环到最后一行输出的部分替换为以下代码。迁移前后应得到相同的三行输出。

```go
for _, key := range []string{"stock:retro", "stock:runner"} {
	state := soroi.Get[int](client, key)
	fmt.Println(key, state.Data, state.HasData)
}
state := soroi.Get[int](client, "stock:retro")
fmt.Println(state.HasData, state.Fetching, state.Err)
```

在新版中，不指定结果类型时可用 `client.Get(key)` 和 `client.GetState(key)`。两者都只读取[本地缓存](cache.zh-CN.md)，不会发起加载。

## 从 cacheq 迁移到 soroi

`v0.3.0` 是旧名称下的最后一个版本。`v0.3.1` 更名时修改了模块路径、包名和 Redis 默认命名空间。这是补丁版本兼容规则的一次明确例外。

| 迁移前 | 迁移后 |
| --- | --- |
| `github.com/Waterkyuu/cacheq` | `github.com/Waterkyuu/soroi` |
| `github.com/Waterkyuu/cacheq/store/redis` | `github.com/Waterkyuu/soroi/store/redis` |
| `cacheq.` | `soroi.` |

核心库和适配器要一起迁移。导入别名可以保留 `cacheq` 的写法，但新旧模块的类型与错误值身份依然不同。GitHub 重定向不会改变模块声明。

### 滚动升级与 Redis 命名空间

新默认前缀是 `soroi`。从旧默认值滚动升级时，先让新实例沿用旧前缀，确保所有实例使用相同的命名空间和兼容的数据格式。

```go
store, err := redistore.New(remote, redistore.Options{Prefix: "cacheq"})
if err != nil {
	return err
}
```

已经自定义前缀的应用继续使用原值。切换前缀会隔离结果、标签和通知，冷缓存可能增加回源压力。旧记录与失效元数据仍留在原命名空间。清理前先验证[跨实例失效](shared-invalidation.zh-CN.md)。

## 目标版本选择

跨 `v0` 次版本时，先查看目标标签对应的发布说明和文档。验证应用对缓存缺失、零值、取消和刷新行为的处理。在线文档与 `main` 可能包含目标版本尚未发布的变化。

## 版本号

以 `v0.1.0` 为例，三个数字依次是主版本、次版本和补丁版本。

| 升级 | 含义 |
| --- | --- |
| `v0.1.0` → `v0.1.1` | 保持兼容的缺陷修复、文档或性能改进；原来受支持的用法继续有效 |
| `v0.1.x` → `v0.2.0` | 新功能或弃用；也可能包含破坏性变更，必须提供迁移说明 |
| `v0.x.y` → `v1.0.0` | 确立稳定的公开 API |
| `v1.0.0` → `v1.1.0` | 向后兼容的功能新增或弃用 |
| `v1.x.y` → `v2.0.0` | 公开 API 的破坏性变更；Go 还要求模块和导入路径带 `/v2` 后缀 |

所有阶段的补丁版本都保持兼容，不新增公开功能。即使在 `v0` 阶段，也优先采用
兼容改动；包含破坏性变更的版本必须在发布说明中写清受影响的 API 或行为，以及
用户如何迁移。

## 弃用策略

从 `v1` 起，弃用声明使用 Go 的 `Deprecated:` 注释，提供替代方式，并至少保留
一个次版本，才允许在后续主版本中删除。在 `v0` 阶段，条件允许时优先提前弃用；
删除功能必须发布次版本，并提供迁移说明。

## 兼容范围

承诺覆盖根目录 `soroi` 包的公开声明，以及源码注释和功能文档中明确说明的行为，
包括配置默认值、缓存新鲜期、请求共享、取消、失效和订阅。修改这些约定，导致
受支持的用法不再成立，属于破坏性变更；修正违背文档的行为属于缺陷修复。

使用带字段名的结构体字面量，以便兼容版本可以新增字段；用 `errors.Is` 判断公开
错误值。按位置初始化字段、错误消息的精确文本、内部实现、性能测量结果和未明确
约定的并发顺序不属于承诺。独立示例、文档站和发布工具不属于根包的 API 契约。

核心库目前要求 Go 1.22；CI 在 Linux、macOS 和 Windows 上测试 Go 1.22 和最新
稳定版 Go。提高最低 Go 版本必须发布 `v0` 次版本，或从 `v1` 起发布新主版本，
并在发布说明中记录。示例模块可以独立要求更高的 Go 版本。

## 已发布版本

已发布的 tag 和模块内容不可改写。发布出错时应发布新版本，不得移动、删除或复用
旧 tag。普通提交不会发布新版本。发布操作见
[发布指南](https://github.com/Waterkyuu/soroi/blob/main/.github/RELEASING.md)，模块路径规则见
[Go 版本说明](https://go.dev/doc/modules/version-numbers)。

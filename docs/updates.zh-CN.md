# 原子缓存更新

[English](updates.en-US.md)

保存资料后，服务端返回 Bob，已打开的列表却还显示 Alice。只修改第 42 号用户，同时让界面手里的旧快照保持原样。

## 初始数据与缓存快照

在修改用户列表前，用 `GetState` 保存当前快照，供之后对比。

```go
// User contains the fields displayed in a user list.
type User struct {
	// ID identifies the user within the list.
	ID int
	// Name contains the user's display name.
	Name string
}
```

```go
client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
defer client.Close()
if err := soroi.Set(client, "users", []User{{ID: 42, Name: "Alice"}}); err != nil {
	panic(err)
}
before := soroi.GetState[[]User](client, "users")
```

`before` 持有原来的切片。复制快照只会复制切片描述符。直接修改 `before.Data[0]` 会改变其他读者看到的内容。

## 不可变数据更新

`Update` 回调先复制列表，再修改副本中 ID 为 42 的用户。

```go
err := soroi.Update(client, "users", func(users []User) ([]User, error) {
	next := slices.Clone(users)
	for i := range next {
		if next[i].ID == 42 {
			next[i].Name = "Bob"
		}
	}
	return next, nil
})
if err != nil {
	panic(err)
}
```

这行数据只有整数和字符串，`slices.Clone` 已经足够。若要改嵌套的映射、切片或指针指向的对象，那一层也要复制。有可用值时，回调在缓存锁外执行一次。数据库写入放在回调外。

## 更新结果与快照隔离

再次读取同一个键，分别检查新旧快照中的用户名。

```go
after := soroi.GetState[[]User](client, "users")
fmt.Println("before:", before.Data[0].Name)
fmt.Println("after:", after.Data[0].Name)
```

```text
before: Alice
after: Bob
```

<details>
<summary>完整示例 · main.go</summary>

```go
package main

import (
	"fmt"
	"slices"
	"time"

	"github.com/Waterkyuu/soroi"
)

// User contains the fields displayed in a user list.
type User struct {
	// ID identifies the user within the list.
	ID int
	// Name contains the user's display name.
	Name string
}

// main updates one cached list item while preserving previously read data.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()
	if err := soroi.Set(client, "users", []User{{ID: 42, Name: "Alice"}}); err != nil {
		panic(err)
	}
	before := soroi.GetState[[]User](client, "users")

	err := soroi.Update(client, "users", func(users []User) ([]User, error) {
		next := slices.Clone(users)
		for i := range next {
			if next[i].ID == 42 {
				next[i].Name = "Bob"
			}
		}
		return next, nil
	})
	if err != nil {
		panic(err)
	}
	after := soroi.GetState[[]User](client, "users")
	fmt.Println("before:", before.Data[0].Name)
	fmt.Println("after:", after.Data[0].Name)
}
```

</details>

## 并发写入冲突

假设回调读到 Alice，随后推送写入 Carol，最后回调返回 Bob。此时 `Update` 返回 `ErrUpdateConflict`，界面保留 Carol。重新读取状态，判断改名是否仍然合适。回调自己返回错误也不会提交计算结果。

| 已知信息 | 选择 |
| --- | --- |
| 服务端给出了完整结果 | `Set` 发布新值，取代更早的加载。 |
| 只知道某一行的改动 | `Update` 在该键未被并发修改时提交。 |
| 修改可能影响排序、成员或总数 | [使列表失效](invalidation.zh-CN.md)，由数据源重新计算。 |

## 错误处理

| 条件 | 错误 |
| --- | --- |
| 没有可用数据，或数据已超过 `MaxAge` | `ErrNoData` |
| 回调计算期间同键状态发生变化 | `ErrUpdateConflict` |
| 回调为 nil | `ErrNoUpdater` |
| 查询键非法 | `ErrInvalidKey` |
| 回调数据类型与键已有类型不一致 | `ErrTypeMismatch` |
| Client 已关闭，包括回调执行期间关闭 | `ErrClosed` |
| 回调返回业务错误 | 原样返回该错误 |

通过 `errors.Is` 判断库错误。缺失、校验失败和客户端已关闭等情况不会运行回调；回调已经开始后关闭 Client，会阻止其结果写入。

## 查询状态与诊断事件

更新成功后，`Get` 读取新数据，已有 `Query` 通过 `Updates()` 接收新状态。已经返回给调用者的快照不会被替换，因此仍需遵守共享数据只读的约定。

成功更新产生 `EventLocalWrite`，原因为 `ReasonSet`。冲突不会产生成功写入事件。事件字段见[诊断事件](events.zh-CN.md)。

[把这一步接到写入之后](mutations.zh-CN.md)

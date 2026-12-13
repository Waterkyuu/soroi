# Getting started

[简体中文](getting-started.zh-CN.md)

The product page and cart both display the stock of the Retro skateboard. Each calls `Fetch` once. Within the one-minute freshness window, the two reads require just one call to the source.

## Client initialization and reuse

Create one `Client` at application startup and pass it to the product page and cart so both views share a cache.

```go
client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
defer client.Close()
```

The core package is `github.com/Waterkyuu/soroi` for Go 1.22+. These snippets form one `main` function. The owner closes the client at shutdown. Creating one per request would give each page an empty cache.

## Data loader

A counter inside the loader distinguishes calls to the source from reads by the two views.

```go
var reads atomic.Int32
stock := func(context.Context) (int, error) {
	reads.Add(1)
	return 10, nil
}
```

Defining `stock` does no work. Its return type tells soroi that this query produces an `int`. In an application the body would read inventory using the supplied context.

## Query keys and cache hits

Both views use the key `stock:retro`. Each receives a stock count, but only a read without fresh data needs a load.

```go
for _, page := range []string{"product", "cart"} {
	n, err := soroi.Fetch(context.Background(), client, "stock:retro", stock)
	if err != nil {
		panic(err)
	}
	fmt.Println(page, n)
}
fmt.Println("source reads", reads.Load())
```

```text
product 10
cart 10
source reads 1
```

The first `Fetch` waits for the loader. The cart arrives within the minute specified by `StaleTime`, so the second call returns the stored 10. That minute starts when the value is stored. Reading it leaves the deadline unchanged.

<details>
<summary>Complete example · main.go</summary>

```go
package main

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main counts source reads across two views sharing one stock key.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()

	var reads atomic.Int32
	stock := func(context.Context) (int, error) {
		reads.Add(1)
		return 10, nil
	}

	for _, page := range []string{"product", "cart"} {
		n, err := soroi.Fetch(context.Background(), client, "stock:retro", stock)
		if err != nil {
			panic(err)
		}
		fmt.Println(page, n)
	}
	fmt.Println("source reads", reads.Load())
}
```

</details>

## Cache reuse conditions

Vary one condition at a time and compare the returned values and load counts.

| Change | What to expect |
| --- | --- |
| Set `StaleTime` to zero | The two sequential calls load twice. Calls that overlap can still share work. |
| Give the cart the key `stock:runner` | Another product gets its own cache entry. Include the shop or tenant when it affects stock. |
| Return `0, nil` | Both pages show zero stock. Zero is a valid result. |

## Subscriptions and batching

`Fetch` answers once. For an open cart, [subscribe to stock changes](queries.en-US.md). When checkout already knows the remaining stock, [publish it directly](cache.en-US.md). For a list of products, [batch the keys](batching.en-US.md).

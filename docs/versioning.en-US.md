# Versioning and migration

[简体中文](versioning.zh-CN.md)

A cache API migration must preserve the distinction between a miss and a valid zero value. For inventory, zero means sold out, while a miss means the quantity is unknown.

## Cache read API migration

Check the version of `github.com/Waterkyuu/soroi` in your module’s `go.mod`. The example below uses the API introduced in `v0.4.0-alpha.0.2`.

| Read | `v0.3.2` and `v0.4.0-alpha.0.1` | `v0.4.0-alpha.0.2` and `v0.4.0-alpha.0.3` |
| --- | --- | --- |
| Value and availability | Read `Data` and `HasData` from the snapshot returned by `Get[V]` | `value, ok := soroi.Get[V](client, key)` |
| Full snapshot | `soroi.Get[V](client, key)` | `soroi.GetState[V](client, key)` |

Store a count only for `stock:retro`, then read both products. Both counts are zero. Show “sold out” only when `ok` is true. Stock for `stock:runner` is still unknown.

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

If the old code inspected snapshot fields on the result of `Get`, switch to `GetState`. A view can keep showing the quantity while `Fetching` is true and surface a refresh error separately.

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
<summary>Complete example · main.go</summary>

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

For a project still on `v0.3.2`, replace the loop and the remaining statements in `main` with this code. Both versions should print the same three lines.

```go
for _, key := range []string{"stock:retro", "stock:runner"} {
	state := soroi.Get[int](client, key)
	fmt.Println(key, state.Data, state.HasData)
}
state := soroi.Get[int](client, "stock:retro")
fmt.Println(state.HasData, state.Fetching, state.Err)
```

In the newer API, the untyped methods are `client.Get(key)` and `client.GetState(key)`. Both read the [local cache](cache.en-US.md). Neither starts a load.

## Migrating from cacheq to soroi

`v0.3.0` is the last release under the old name. The rename in `v0.3.1` changed module paths, package names and the default Redis namespace. This was an explicit exception to the patch compatibility policy.

| Before | After |
| --- | --- |
| `github.com/Waterkyuu/cacheq` | `github.com/Waterkyuu/soroi` |
| `github.com/Waterkyuu/cacheq/store/redis` | `github.com/Waterkyuu/soroi/store/redis` |
| `cacheq.` | `soroi.` |

Migrate the core and adapter together. An import alias can retain the spelling `cacheq`, but types and error values from the two module paths remain distinct. GitHub redirects cannot change the module declaration.

### Rolling upgrades and Redis namespaces

The new default prefix is `soroi`. For a rolling upgrade from the old default, configure new instances with the previous prefix until all instances share a compatible format and namespace.

```go
store, err := redistore.New(remote, redistore.Options{Prefix: "cacheq"})
if err != nil {
	return err
}
```

Keep any custom prefix unchanged. A prefix change separates results, tags and notifications. Cold keys can raise source traffic. Old records and invalidation metadata remain in the previous namespace. Verify [cross-instance invalidation](shared-invalidation.en-US.md) before retiring it.

## Target version selection

Check the release notes and guides at the target tag, especially across `v0` minor versions. Verify the application's cache misses, zero values, cancellation and refresh behavior. The website and `main` may describe changes outside the pinned release.

## Version numbers

For `v0.1.0`, the three numbers are the major, minor, and patch versions.

| Upgrade | Meaning |
| --- | --- |
| `v0.1.0` → `v0.1.1` | Compatible bug fixes, documentation, or performance improvements; existing supported usage keeps working |
| `v0.1.x` → `v0.2.0` | New features or deprecations; may also contain breaking changes, with migration instructions |
| `v0.x.y` → `v1.0.0` | Establishes a stable public API |
| `v1.0.0` → `v1.1.0` | Backward-compatible additions or deprecations |
| `v1.x.y` → `v2.0.0` | Breaking public API changes; Go also requires a `/v2` module and import path suffix |

Patch releases preserve compatibility in every stage and do not introduce new
public features. Prefer compatible changes during `v0` too; any breaking release
must explain the affected APIs or behavior and how to migrate in its release notes.

## Deprecation policy

From `v1`, mark deprecated declarations with Go's `Deprecated:` comments and
provide a replacement. Keep them for at least one minor release before removal
in a later major version. During `v0`, advance deprecation is preferred when
practical; removals require a minor release and migration instructions.

## Compatibility scope

The promise covers the root `soroi` package's exported declarations and behavior
specified in its source comments and guides, including option defaults, cache
freshness, request sharing, cancellation, invalidation, and subscriptions.
Changing these in a way that breaks supported usage is a breaking change;
correcting behavior that contradicts the documentation is a bug fix.

Use keyed struct literals so compatible releases can add fields. Use `errors.Is`
for exported error values. Positional struct literals, exact error message text,
unexported internals, performance measurements, and undocumented concurrent
ordering are outside the promise. Standalone examples and website or release
tooling are outside the root package's API contract.

The core library currently requires Go 1.22; CI tests Go 1.22 and the latest
stable Go on Linux, macOS, and Windows. Raising the minimum Go version requires
a `v0` minor or, from `v1`, a major release and release notes. Example modules
may require newer Go versions independently.

## Published releases

Published tags and module contents are immutable. Fix a bad release with a new
version instead of moving, deleting, or reusing its tag. Ordinary commits do not
publish releases. See the [release guide](https://github.com/Waterkyuu/soroi/blob/main/.github/RELEASING.md)
for publishing and [Go's version rules](https://go.dev/doc/modules/version-numbers)
for module paths.

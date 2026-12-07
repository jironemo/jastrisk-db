# jastrisk-db

A relational database management system (RDBMS) built on top of a custom hybrid LSM/B+Tree storage engine (`storage-engine/`, modified GoLevelDB), featuring a cross-language **code-style Query DSL**, a **canonical AST**, **secondary indexes**, **compact binary row encoding**, and **type-safe fluent SDKs** for Go, Java, and Python.

---

## Architecture Overview (Phase 1 + Phase 2)

- **Phase 1 — Hybrid Storage Engine (`./storage-engine`, `github.com/jironemo/goleveldb-modified`)**:
  - Wired into `go.mod` via `replace github.com/syndtr/goleveldb => ./storage-engine`.
  - In-memory B+Tree index per SSTable level (`leveldb/hbtree`) storing physical offsets (`FileID`, `Offset`, `Length`, `Seq`, `Type`) for direct `pread` access (`readDirect`, `NoCompression` enforced).
  - **AI Shield** (`leveldb/learned` MLP existence predictor + Overflow Bloom filter via `checkExistenceInSSTables`) to short-circuit negative lookups without disk I/O.
  - Range scan primitive (`DB.RangeQuery`) merging level B+Trees with active/frozen MemTables, plus `DB.NumEntries()` and transactions (`leveldb/db_transaction.go`).
  - Prototype join (`leveldb/join.go`) demonstrating Indexed Nested-Loop Join (INLJ) + AI Shield across separate KV DBs.

- **Phase 2 — RDBMS, Query DSL, AST & Multi-Language SDKs (`jastrisk-db`)**:
  - Replaces the early flat-file + `google/btree` prototype in `internal/storage/` with `./storage-engine`.
  - Adds a **System Catalog**, **Compact Binary Row & Order-Preserving Key Codecs**, **Secondary Indexes**, **DDL/DML/DQL execution**, a **Code-Style DSL Parser**, a **Logical/Physical Query Planner**, and **Go / Java / Python Fluent SDKs** targeting one canonical AST.

---

## Current Repository Structure

```text
jastrisk-db/
├── go.mod                      # module jastrisk-dbms (replace github.com/syndtr/goleveldb => ./storage-engine)
├── storage-engine/             # git submodule: modified goleveldb (Phase 1 hybrid engine)
├── api/dbms.go                 # public RDBMS API entrypoints (stub)
├── querylang/                  # Phase 2 DSL AST, compiler/validator, runtime (stubs)
│   ├── ast.go
│   ├── compiler.go
│   └── runtime.go
├── internal/
│   ├── parser/                 # early prototype parser (to be upgraded to full DSL lexer/parser)
│   ├── storage/                # early flat-file + google/btree prototype (to be replaced by storage-engine)
│   └── types/                  # early Schema/Record definitions (to be upgraded to full type system)
├── cmd/
│   ├── dbms-server/            # TCP server prototype
│   └── dbms-client/            # TCP client prototype
└── scripts/                    # helper/test data scripts
```

---

## Phase 2 Design Specification

### 1. Storage Layout & Encoding (On Top of `storage-engine`)

To support secondary indexes and **atomic DML** (`INSERT`, `UPDATE`, `DELETE`) using `leveldb.Batch`, tables, catalog metadata, and secondary indexes share a key-prefixed keyspace inside GoLevelDB:

| Namespace | Key Encoding | Value Encoding |
| :--- | :--- | :--- |
| **System Catalog** | `0x00 \|\| "t:" \|\| tableName` | Serialized `TableSchema` (columns, types, PK, indexes) |
| **Table Row (Primary)** | `0x01 \|\| tableID(2B) \|\| encodePK(pk)` | Compact binary row tuple |
| **Secondary Index** | `0x02 \|\| tableID(2B) \|\| indexID(1B) \|\| encodeCol(val) \|\| 0x00 \|\| encodePK(pk)` | Empty `[]byte{}` (or covering columns) |

#### Order-Preserving Key Encoding
Keys are encoded so plain lexicographical `bytes.Compare` inside `hbtree.BTree` and `DB.RangeQuery` preserves relational order:
- `INT64` / `INT32`: big-endian with sign-bit flipped (`uint64(v) ^ (1 << 63)`).
- `FLOAT64`: IEEE 754 order-preserving bit transform.
- `DATE` / `TIMESTAMP`: Unix nanoseconds/days encoded as order-preserving `INT64`.
- `STRING` / `BYTES`: escaped null bytes + `0x00` terminator in composite secondary index keys.

#### Compact Binary Row Format
Row values use an **offset-table tuple format** for $O(1)$ projected column reads (projection pushdown without unpacking unused columns):

```text
[Version: 1B] [ColCount: 2B] [NullBitmap: ceil(N/8)B] [Offsets: N × uint32] [Column Payloads...]
```

> **Note for `storage-engine/`**: `checkExistenceInSSTables` in `storage-engine/leveldb/db.go` is currently package-private; export a thin wrapper (e.g., `CheckExistence(ukey []byte) bool`) so `jastrisk-db`'s physical planner/executor can invoke the AI Shield directly.

---

### 2. Code-Style Query DSL (String DSL + Type-Safe SDKs)

All operations use a uniform, left-to-right **method-chaining pipeline** familiar across Go, Java, Python, TypeScript/JS, and C#:

```js
// DDL
db.createTable("orders", {
  order_id: int().primaryKey(),
  customer_id: int().notNull(),
  store_id: int(),
  order_date: date(),
  promotion_id: int()
})
db.createIndex("idx_orders_customer", "orders", ["customer_id"])

// DML (atomically updates primary row + all secondary indexes via Batch)
db.insert("orders").values({ order_id: 1, customer_id: 45308, store_id: 33, order_date: "2021-08-26" })
db.update("orders").set({ store_id: 34 }).where(o => o.order_id == 1)
db.delete("orders").where(o => o.order_id == 1)

// DQL (Relational Algebra: σ, π, ⋈, γ, τ)
db.from("orders", "o")
  .join("customers", "c", (o, c) => o.customer_id == c.customer_id)
  .where((o, c) => c.city == "Mumbai" && o.order_date >= "2021-01-01")
  .groupBy("c.city")
  .agg({ total_orders: count("o.order_id") })
  .orderBy("total_orders", "desc")
  .limit(10)
```

#### Cross-Language Type-Safe Fluent SDKs (Go, Java, Python)
Both the **String DSL** and the **Go / Java / Python SDKs** emit the **exact same canonical AST** (serialized via JSON/wire protocol to `dbms-server`, or executed in-process in Go):
- **Go**: Generic `Table[T]` and `Col[V]` descriptors (`Orders.CustomerID.Eq(Customers.CustomerID)`).
- **Java**: Generic `Table<T>` and `Col<V>` descriptors (`Orders.customerId.eq(Customers.customerId)`).
- **Python**: Two-layer type safety:
  1. *Static check-time safety*: Generated schema models using PEP 484 `Generic[T]` / `Col[V]` descriptors (`Orders.customer_id == Customers.customer_id`), verified ahead-of-time by `mypy --strict` / `pyright`.
  2. *Runtime AST validation*: Server/engine validates every AST expression against the System Catalog before execution.

---

### 3. Canonical AST & Optimizer Design (`querylang/`)

Split the AST into three layers:

1. **Statements (`Stmt`)**:
   - **DDL**: `CreateTableStmt`, `CreateIndexStmt`, `DropTableStmt`, `DropIndexStmt`
   - **DML**: `InsertStmt`, `UpdateStmt`, `DeleteStmt`
   - **DQL / Diagnostics**: `QueryStmt`, `ExplainStmt`
   - **Transactions**: `BeginStmt`, `CommitStmt`, `RollbackStmt` (backed by `leveldb.Transaction`)
2. **Relational Operators (`RelNode`)**:
   - *Logical*: `ScanNode`, `FilterNode` ($\sigma$), `ProjectNode` ($\pi$), `JoinNode` ($\bowtie$ Inner/Left), `AggregateNode` ($\gamma$), `SortNode` ($\tau$), `LimitNode`, `DistinctNode`.
   - *Physical (Engine-Mapped)*:
     - `PKPointGetNode` $\rightarrow$ AI Shield (`CheckExistence`) + `BTree.Search` + `readDirect`
     - `PKRangeScanNode` $\rightarrow$ `DB.RangeQuery(start, end)`
     - `IndexRangeScanNode` $\rightarrow$ `DB.RangeQuery(idxStart, idxEnd)` + PK fetch
     - `INLJoinNode` $\rightarrow$ Indexed Nested-Loop Join + AI Shield (over PK or secondary index, smaller table via `NumEntries()` as outer)
     - `HashJoinNode` $\rightarrow$ fallback when no PK/secondary index exists on the join key
3. **Scalar Expressions (`Expr`)**:
   - `LiteralExpr`, `ColRefExpr`, `UnaryExpr` (`!`, `-`, `IS NULL`, `IS NOT NULL`), `BinaryExpr` (`==`, `!=`, `<`, `<=`, `>`, `>=`, `&&`, `||`, `+`, `-`, `*`, `/`), `CallExpr` (`count`, `sum`, `avg`, `min`, `max`, `like`, `in`).

---

## Phase 2 Implementation Roadmap

1. **Step 1 — System Catalog & Binary Codecs**
   - Order-preserving key encoder/decoder + compact offset-table row codec.
   - Catalog persistence in `storage-engine` + atomic secondary index maintenance via `leveldb.Batch`.
   - Export `CheckExistence` in `storage-engine/leveldb/db.go`; retire `github.com/google/btree` from `internal/storage`.
2. **Step 2 — Canonical AST & Schema Validator (`querylang/ast.go`)**
   - Define `Stmt`, `RelNode`, `Expr`, JSON/wire serialization, and type-checking against the System Catalog.
3. **Step 3 — Code-Style DSL Lexer & Parser (`internal/parser/` & `querylang/compiler.go`)**
   - Pratt / recursive-descent parser for chained DDL, DML, and DQL expressions emitting canonical AST nodes.
4. **Step 4 — Logical Optimizer & Physical Executor (`querylang/runtime.go`)**
   - Predicate & range pushdown (`PKPointGet`, `PKRangeScan`, `IndexRangeScan`), projection pruning, `INLJoinNode` (with AI Shield), `HashJoinNode`, `AggregateNode`, `SortNode`, `ExplainStmt`.
   - Wire into `api/dbms.go` and `cmd/dbms-server`.
5. **Step 5 — Type-Safe SDKs & Schema Codegen (`sdk/go`, `sdk/java`, `sdk/python`)**
   - Typed fluent builders + schema generator targeting the canonical AST wire protocol, benchmarked against the 12-table retail warehouse dataset.

---

## Environment Note

- If `go build ./...` fails to fetch `github.com/google/btree@v1.1.3` due to TLS (`x509`) errors or offline mode, verify the local system clock and finish Step 1's migration off the legacy `internal/storage` `google/btree` prototype (`storage-engine` tests run cleanly using locally cached modules: `cd storage-engine && go test ./leveldb -run TestHybrid`).

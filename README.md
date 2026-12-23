# baranka

A simple and flexible helper for preparing SQL queries with positional parameters for SQL databases like PostgreSQL, MySQL, or SQLite.

## Features

- Generates SQL value blocks with correct placeholders (`$1`, `$2`, ... or `?`)
- Supports custom value templates (e.g., `(%s)`)
- Collects arguments for use with database drivers
- Detects rows of different widths and too many PostgreSQL parameters
- Supports SQL expressions with placeholders and arguments
- Easily extensible with options

## Installation

```sh
go get github.com/kaatinga/baranka
```

## Usage

### Basic Example

```go
import "github.com/kaatinga/baranka"

b := baranka.New()
b.Add(1, "foo")
b.Add(2, "bar")

query := "INSERT INTO my_table (id, name) VALUES " + b.Values()
args := b.Args()
// Use query and args with your database/sql driver
```

### Using Options

You can customize the placeholder format and value template:

```go
b := baranka.New(
    baranka.WithIncludeTemplate("(%s)"),
    baranka.WithPlaceholderFormat(baranka.PlaceholderFormatQuestionMark),
)

b.Add(1, "foo")
b.Add(2, "bar")

query := "INSERT INTO my_table (id, name) VALUES " + b.Values()
// VALUES (?,?),\n(?,?)
args := b.Args()
// [1, "foo", 2, "bar"]
```

### Using Expressions

You can embed SQL expressions with their own placeholders and arguments using the `Expression` type.

#### How to use `Expression`

- Create expressions with `NewExpression(template, args...)`.
- The template uses `%s` for each argument you want to substitute with a placeholder.
- The number of `%s` in the template **must match** the number of arguments — `NewExpression` panics on a mismatch or if the template contains any other `%` verb.
- The arguments are copied, so changing the slice passed as `args...` afterwards does not affect the expression.
- Placeholders (`$1`, `$2`, `?`, etc.) will be substituted for each `%s` in the template, and the corresponding values will be appended to the argument list.

#### Example

```go
b := baranka.New(baranka.WithPlaceholderFormat(baranka.PlaceholderFormatDollar))

b.Add(baranka.NewExpression("POINT(%s %s)", 10.1, 20.2))
b.Add(baranka.NewExpression("POINT(%s %s)", 11.1, 21.2))

query := "INSERT INTO points (geom) VALUES " + b.Values()
// Resulting VALUES: (POINT($1 $2)),\n(POINT($3 $4))
args := b.Args()
// [10.1, 20.2, 11.1, 21.2]
```

## API

### `New(opts ...Option) *Baranka`

Creates a new Baranka helper with optional configuration. The zero value
(`var b baranka.Baranka`) is also ready to use and behaves like `New()` without
options.

### `(*Baranka) Add(args ...any)`

Adds a new block of values and collects arguments. Supports `Expression` for SQL fragments.
An `*Expression` is handled the same way, and a nil one becomes a `NULL` value.

A call without arguments is ignored.

### `(*Baranka) Err() error`

Validates the collected rows. `Add`, `Values` and `Args` never fail, so call
`Err` after adding all the rows and before running the query. The returned error
can be matched with `errors.Is`:

- `ErrRowWidth` — the rows have different numbers of values. An `Expression`
  counts as one value, however many arguments it carries.
- `ErrTooManyParameters` — there are more than 65535 arguments, the PostgreSQL
  limit for one statement. This is checked only for
  `PlaceholderFormatDollar`; other databases have their own limits. Split the
  rows into several statements to stay under it.

### `(*Baranka) Args() []any`

Returns an independent snapshot of the collected arguments in order. The
returned slice remains unchanged if the Baranka instance is reset, reused, or
modified later.

### `(*Baranka) Reset()`

Clears the collected arguments and value blocks, releases references to their
contents, clears the error reported by `Err`, and restarts dollar placeholders at `$1`. Allocated slice capacity is
kept so the instance can be reused efficiently.

### `(*Baranka) Values() string`

Returns the SQL value blocks as a string, e.g. `($1,$2),\n($3,$4)` or `(?,?)`.

### Options

Every option constructor returns the exported type `Option`, so options can be
collected conditionally:

```go
var opts []baranka.Option
if mysql {
    opts = append(opts, baranka.WithPlaceholderFormat(baranka.PlaceholderFormatQuestionMark))
}
b := baranka.New(opts...)
```

- `WithIncludeTemplate(template string)`  
  Sets the template for value blocks (default: `(%s)`). The template must contain exactly one `%s` and no other `%` verbs; `WithIncludeTemplate` panics otherwise.

- `WithPlaceholderFormat(format PlaceholderFormat)`  
  Sets the placeholder format:  
  - `PlaceholderFormatDollar` (default, for PostgreSQL: `$1`, `$2`, ...)  
  - `PlaceholderFormatQuestionMark` (for MySQL/SQLite: `?`)

- `WithBlocksLength(length int)`  
  Pre-allocates the argument and value-block slices for performance. The length
  must be non-negative; a negative length causes an immediate panic.

## Example: Bulk Insert

```go
b := baranka.New(
    baranka.WithIncludeTemplate("(%s)"),
    baranka.WithPlaceholderFormat(baranka.PlaceholderFormatDollar),
)

for _, row := range rows {
    b.Add(row.ID, row.Name)
}
if err := b.Err(); err != nil {
    return err
}

query := "INSERT INTO users (id, name) VALUES " + b.Values()
args := b.Args()
// db.Exec(query, args...)
```

## Testing

Run tests with:

```sh
go test ./...
```

## License

This project is licensed under the MIT License. See the [LICENSE.md](LICENSE.md) file for details.

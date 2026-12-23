package baranka

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

const defaultTemplate = "(%s)"

// maxDollarParameters is the PostgreSQL limit on parameters in one statement:
// the wire protocol sends their number as a 16-bit integer.
const maxDollarParameters = 65535

var (
	// ErrRowWidth is reported by Err when rows have different numbers of values.
	ErrRowWidth = errors.New("baranka: rows have different numbers of values")
	// ErrTooManyParameters is reported by Err when the collected arguments
	// exceed the PostgreSQL limit of 65535 parameters per statement.
	ErrTooManyParameters = errors.New("baranka: too many parameters")
)

// Baranka builds a SQL VALUES block and collects the matching arguments.
// The zero value is ready to use and is equivalent to New() without options.
type Baranka struct {
	count             int // placeholders generated so far
	expectedBlocks    int
	args              []any
	placeholderFormat PlaceholderFormat
	template          string // empty means defaultTemplate
	blocks            []string
	rowWidth          int   // number of values in the first row
	rowErr            error // first row width mismatch
}

// New creates a new Baranka.
func New(opts ...Option) *Baranka {
	var b Baranka
	b.applyOptions(opts)

	return &b
}

// Add appends a new block of arguments and generates corresponding placeholders.
// An *Expression is handled like an Expression; a nil one becomes a NULL value.
// A call without arguments is ignored. Add does not fail on invalid input;
// call Err once all the rows are added to validate them.
func (b *Baranka) Add(newArgs ...any) {
	if len(newArgs) == 0 {
		return
	}

	newArgs = derefExpressions(newArgs)

	if b.rowWidth == 0 {
		b.rowWidth = len(newArgs)
	} else if b.rowErr == nil && len(newArgs) != b.rowWidth {
		b.rowErr = fmt.Errorf("%w: row %d has %d, expected %d", ErrRowWidth, len(b.blocks)+1, len(newArgs), b.rowWidth)
	}

	extractedArgs := extractArgs(newArgs)

	if b.args == nil {
		b.args = make([]any, 0, b.expectedBlocks*len(extractedArgs))
	}
	b.args = append(b.args, extractedArgs...)

	if b.blocks == nil {
		b.blocks = make([]string, 0, b.expectedBlocks)
	}

	template := b.template
	if template == "" {
		template = defaultTemplate
	}
	b.blocks = append(b.blocks, fmt.Sprintf(template, strings.Join(b.getPlaceholders(newArgs), ",")))
}

// Err reports whether the collected rows can form a valid statement. It returns
// an error matching ErrRowWidth if the rows have different numbers of values
// (an Expression counts as one value), and one matching ErrTooManyParameters if
// dollar placeholders are used and there are more than 65535 arguments. If both
// apply, the error matches both. Reset clears the error.
func (b *Baranka) Err() error {
	var limitErr error
	if b.placeholderFormat == PlaceholderFormatDollar && len(b.args) > maxDollarParameters {
		limitErr = fmt.Errorf("%w: %d, the limit is %d", ErrTooManyParameters, len(b.args), maxDollarParameters)
	}

	return errors.Join(b.rowErr, limitErr)
}

// Reset clears the collected arguments, blocks and error, releasing references
// while keeping allocated capacity so the instance can be reused without
// re-allocating.
func (b *Baranka) Reset() {
	b.count = 0
	b.rowWidth = 0
	b.rowErr = nil
	clear(b.args)
	clear(b.blocks)
	b.args = b.args[:0]
	b.blocks = b.blocks[:0]
}

// derefExpressions replaces every *Expression with the Expression it points to,
// or with nil if the pointer is nil. The input slice is never modified.
func derefExpressions(args []any) []any {
	result := args
	copied := false
	for i, arg := range args {
		expression, ok := arg.(*Expression)
		if !ok {
			continue
		}
		if !copied {
			result = slices.Clone(args)
			copied = true
		}
		if expression == nil {
			result[i] = nil
		} else {
			result[i] = *expression
		}
	}
	return result
}

func extractArgs(args []any) []any {
	capacity, hasExpression := countArgs(args)
	if !hasExpression {
		return args
	}

	return appendArgs(make([]any, 0, capacity), args)
}

// countArgs counts the leaf arguments, recursing into nested expressions.
func countArgs(args []any) (capacity int, hasExpression bool) {
	for _, arg := range args {
		switch typedArg := arg.(type) {
		case Expression:
			nested, _ := countArgs(typedArg.args)
			capacity += nested
			hasExpression = true
		default:
			capacity++
		}
	}
	return capacity, hasExpression
}

// appendArgs flattens args into dst, recursing into nested expressions so that
// the argument order matches the placeholder order produced by getPlaceholders.
func appendArgs(dst []any, args []any) []any {
	for _, arg := range args {
		switch typedArg := arg.(type) {
		case Expression:
			dst = appendArgs(dst, typedArg.args)
		default:
			dst = append(dst, typedArg)
		}
	}
	return dst
}

func (b *Baranka) getPlaceholders(args []any) []string {
	var placeholders = make([]string, 0, len(args))
	for _, arg := range args {
		placeholders = append(placeholders, b.getPlaceholder(arg))
	}
	return placeholders
}

func (b *Baranka) getPlaceholder(arg any) string {
	switch typedArg := arg.(type) {
	case Expression:
		return fmt.Sprintf(typedArg.template, toAny(b.getPlaceholders(typedArg.args))...)
	}

	b.count++

	switch b.placeholderFormat {
	case PlaceholderFormatQuestionMark:
		return "?"
	default:
		return "$" + strconv.Itoa(b.count)
	}
}

func toAny[T any](slice []T) []any {
	result := make([]any, len(slice))
	for i, v := range slice {
		result[i] = v
	}
	return result
}

// Args returns an independent snapshot of the collected arguments in order.
func (b *Baranka) Args() []any {
	return slices.Clone(b.args)
}

// Values returns the SQL value blocks as a string, e.g. ($1,$2),\n($3,$4).
// It does not validate the rows; see Err.
func (b *Baranka) Values() string {
	if len(b.blocks) == 0 {
		return ""
	}

	estimatedSize := 0
	for i := range b.blocks {
		estimatedSize += len(b.blocks[i])
	}
	estimatedSize += (len(b.blocks) - 1) * 2 // 2 for the commas and newlines

	var builder strings.Builder
	builder.Grow(estimatedSize)

	builder.WriteString(b.blocks[0])
	for i := 1; i < len(b.blocks); i++ {
		builder.WriteString(",\n")
		builder.WriteString(b.blocks[i])
	}

	return builder.String()
}

package baranka

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestBaranka_Add_DollarPlaceholders(t *testing.T) {
	b := New(
		WithIncludeTemplate("(%s)"),
		WithPlaceholderFormat(PlaceholderFormatDollar),
	)

	b.Add(1, "foo")
	b.Add(2, "bar")

	expectedArgs := []any{1, "foo", 2, "bar"}
	if len(b.Args()) != 4 {
		t.Fatalf("expected 4 args, got %d", len(b.Args()))
	}
	for i, v := range expectedArgs {
		if b.Args()[i] != v {
			t.Errorf("arg %d: expected %v, got %v", i, v, b.Args()[i])
		}
	}

	values := b.Values()
	if !strings.Contains(values, "($1,$2)") || !strings.Contains(values, "($3,$4)") {
		t.Errorf("unexpected values: %s", values)
	}
}

func TestBaranka_Add_QuestionMarkPlaceholders(t *testing.T) {
	b := New(
		WithIncludeTemplate("(%s)"),
		WithPlaceholderFormat(PlaceholderFormatQuestionMark),
	)

	b.Add(1, 2)
	b.Add(3, 4)

	expectedArgs := []any{1, 2, 3, 4}
	if len(b.Args()) != 4 {
		t.Fatalf("expected 4 args, got %d", len(b.Args()))
	}
	for i, v := range expectedArgs {
		if b.Args()[i] != v {
			t.Errorf("arg %d: expected %v, got %v", i, v, b.Args()[i])
		}
	}

	values := b.Values()
	if !strings.Contains(values, "(?,?)") {
		t.Errorf("unexpected values: %s", values)
	}
}

func TestBaranka_Empty(t *testing.T) {
	b := New()
	args := b.Args()
	if args != nil {
		t.Errorf("expected nil args, got %v", args)
	}
	if b.Values() != "" {
		t.Errorf("expected empty values, got %q", b.Values())
	}
}

func TestBaranka_Add_WithExpression(t *testing.T) {
	b := New(WithBlocksLength(2), WithPlaceholderFormat(PlaceholderFormatDollar))

	type item struct {
		X float32
		Y float32
	}
	points := []item{
		{10.1, 20.2},
		{11.1, 21.2},
	}

	for _, it := range points {
		b.Add(
			Expression{
				template: "ST_SetSRID(ST_Point(%s, %s)",
				args:     []any{it.X, it.Y},
			},
		)
	}

	values := b.Values()
	if !strings.Contains(values, "ST_SetSRID(ST_Point($1, $2)") || !strings.Contains(values, "ST_SetSRID(ST_Point($3, $4)") {
		t.Errorf("unexpected values: %s", values)
	}

	expectedArgs := []any{
		float32(10.1), float32(20.2),
		float32(11.1), float32(21.2),
	}
	args := b.Args()
	if len(args) != len(expectedArgs) {
		t.Fatalf("expected %d args, got %d", len(expectedArgs), len(args))
	}
	for i, v := range expectedArgs {
		if args[i] != v {
			t.Errorf("arg %d: expected %v, got %v", i, v, args[i])
		}
	}

	// Example of how the query could look
	queryTemplate := `
		INSERT INTO test_points (geom)
		VALUES %s
	`
	_ = fmt.Sprintf(queryTemplate, b.Values())
}

func TestBaranka_Reset(t *testing.T) {
	b := New()
	b.Add(1, "foo")
	b.Add(2, "bar")

	b.Reset()

	if len(b.Args()) != 0 {
		t.Errorf("expected no args after reset, got %d", len(b.Args()))
	}
	if b.Args() == nil {
		t.Error("expected reset to preserve a non-nil argument slice")
	}
	if b.Values() != "" {
		t.Errorf("expected empty values after reset, got %q", b.Values())
	}

	b.Add(3, "baz")
	if values := b.Values(); values != "($1,$2)" {
		t.Errorf("expected placeholders to restart at $1, got %q", values)
	}
}

func TestBaranka_Args_ReturnsIndependentSnapshot(t *testing.T) {
	b := New()
	b.Add(1, "foo")

	args := b.Args()
	args[0] = 2
	args[1] = "bar"

	currentArgs := b.Args()
	if currentArgs[0] != 1 || currentArgs[1] != "foo" {
		t.Fatalf("mutating snapshot changed collected arguments: %v", currentArgs)
	}
}

func TestBaranka_Args_SnapshotSurvivesResetAndReuse(t *testing.T) {
	b := New()
	b.Add(1, "foo")
	args := b.Args()

	b.Reset()
	b.Add(2, "bar")

	if args[0] != 1 || args[1] != "foo" {
		t.Fatalf("expected snapshot [1 foo], got %v", args)
	}
}

func TestBaranka_Reset_ClearsReferencesAndPreservesCapacity(t *testing.T) {
	b := New(WithBlocksLength(2))
	b.Add(&struct{}{}, "foo")
	b.Add(&struct{}{}, "bar")

	argsCapacity := cap(b.args)
	blocksCapacity := cap(b.blocks)
	argsBacking := b.args[:cap(b.args)]
	blocksBacking := b.blocks[:cap(b.blocks)]

	b.Reset()

	if cap(b.args) != argsCapacity {
		t.Errorf("expected args capacity %d, got %d", argsCapacity, cap(b.args))
	}
	if cap(b.blocks) != blocksCapacity {
		t.Errorf("expected blocks capacity %d, got %d", blocksCapacity, cap(b.blocks))
	}
	for i, arg := range argsBacking {
		if arg != nil {
			t.Errorf("expected cleared argument at index %d, got %v", i, arg)
		}
	}
	for i, block := range blocksBacking {
		if block != "" {
			t.Errorf("expected cleared block at index %d, got %q", i, block)
		}
	}
}

func TestWithBlocksLength(t *testing.T) {
	for _, length := range []int{0, 2} {
		t.Run(fmt.Sprintf("length_%d", length), func(t *testing.T) {
			b := New(WithBlocksLength(length))
			b.Add(1)

			if values := b.Values(); values != "($1)" {
				t.Errorf("expected ($1), got %q", values)
			}
		})
	}
}

func TestWithBlocksLength_NegativePanics(t *testing.T) {
	defer func() {
		recovered := recover()
		if recovered != "baranka: blocks length must be non-negative" {
			t.Fatalf("unexpected panic: %v", recovered)
		}
	}()

	WithBlocksLength(-1)
}

func TestBaranka_Add_NestedExpression(t *testing.T) {
	b := New()

	b.Add(NewExpression("ST_SetSRID(%s, %s)", NewExpression("ST_Point(%s, %s)", 10.1, 20.2), 4326))

	values := b.Values()
	if values != "(ST_SetSRID(ST_Point($1, $2), $3))" {
		t.Errorf("unexpected values: %s", values)
	}

	expectedArgs := []any{10.1, 20.2, 4326}
	args := b.Args()
	if len(args) != len(expectedArgs) {
		t.Fatalf("expected %d args, got %d", len(expectedArgs), len(args))
	}
	for i, v := range expectedArgs {
		if args[i] != v {
			t.Errorf("arg %d: expected %v, got %v", i, v, args[i])
		}
	}
}

func TestBaranka_Add_SingleExpression(t *testing.T) {
	b := New()
	b.Add(NewExpression("lower(%s)", "FOO"))

	if values := b.Values(); values != "(lower($1))" {
		t.Errorf("unexpected values: %s", values)
	}
	args := b.Args()
	if len(args) != 1 || args[0] != "FOO" {
		t.Errorf("expected [FOO], got %v", args)
	}
}

func TestNewExpression_Panics(t *testing.T) {
	expectPanic := func(name string, f func()) {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("expected panic")
				}
			}()
			f()
		})
	}

	expectPanic("too few args", func() { NewExpression("POINT(%s %s)", 1.0) })
	expectPanic("too many args", func() { NewExpression("POINT(%s)", 1.0, 2.0) })
	expectPanic("other verb", func() { NewExpression("POINT(%d)", 1) })
}

func TestWithIncludeTemplate_Invalid(t *testing.T) {
	for _, template := range []string{"()", "(%s, %s)", "(%d)", "(%s, %d)", ""} {
		t.Run(template, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("expected panic")
				}
			}()
			WithIncludeTemplate(template)
		})
	}

	b := New(WithIncludeTemplate("ROW(%s)"))
	b.Add(1)
	if values := b.Values(); values != "ROW($1)" {
		t.Errorf("expected custom template to apply, got %q", values)
	}
}

func BenchmarkExtractArgs_Original(b *testing.B) {
	// Create test data with 200 blocks worth of args
	args := make([]any, 0, 200)
	for i := range 200 {
		if i%3 == 0 {
			args = append(args, Expression{
				template: "ST_Point(%s, %s)",
				args:     []any{float64(i), float64(i + 1)},
			})
		} else {
			args = append(args, i, "value"+string(rune(i)))
		}
	}

	for b.Loop() {
		// Original single-pass version
		extractedArgs := make([]any, 0, len(args))
		for _, arg := range args {
			switch typedArg := arg.(type) {
			case Expression:
				extractedArgs = append(extractedArgs, typedArg.args...)
			default:
				extractedArgs = append(extractedArgs, typedArg)
			}
		}
		_ = extractedArgs
	}
}

func BenchmarkExtractArgs_TwoPass(b *testing.B) {
	args := make([]any, 0, 200)
	for i := range 200 {
		if i%3 == 0 {
			args = append(args, Expression{
				template: "ST_Point(%s, %s)",
				args:     []any{float64(i), float64(i + 1)},
			})
		} else {
			args = append(args, i, "value"+string(rune(i)))
		}
	}

	for b.Loop() {
		// Two-pass version with capacity estimation
		capacity := 0
		for _, arg := range args {
			switch typedArg := arg.(type) {
			case Expression:
				capacity += len(typedArg.args)
			default:
				capacity++
			}
		}

		extractedArgs := make([]any, 0, capacity)
		for _, arg := range args {
			switch typedArg := arg.(type) {
			case Expression:
				extractedArgs = append(extractedArgs, typedArg.args...)
			default:
				extractedArgs = append(extractedArgs, typedArg)
			}
		}
		_ = extractedArgs
	}
}

func BenchmarkValues_StringsJoin(b *testing.B) {
	b.ReportAllocs()
	// Create Baranka with 200 blocks
	baranka := New()
	for i := range 200 {
		baranka.Add(i, "value"+string(rune(i)))
	}

	for b.Loop() {
		result := strings.Join(baranka.blocks, ",\n")
		_ = result
	}
}

func BenchmarkValues_StringsBuilder(b *testing.B) {
	b.ReportAllocs()
	// Create Baranka with 200 blocks
	baranka := New()
	for i := range 200 {
		baranka.Add(i, "value"+string(rune(i)))
	}

	for b.Loop() {
		baranka.Values()
	}
}

func TestBaranka_ZeroValue(t *testing.T) {
	var b Baranka
	if values := b.Values(); values != "" {
		t.Errorf("expected empty values, got %q", values)
	}

	b.Add(1, 2)
	b.Add(3, 4)
	if values := b.Values(); values != "($1,$2),\n($3,$4)" {
		t.Errorf("unexpected values: %q", values)
	}
	if args := b.Args(); !slices.Equal(args, []any{1, 2, 3, 4}) {
		t.Errorf("unexpected args: %v", args)
	}
}

func TestBaranka_ZeroValue_ResetBeforeAdd(t *testing.T) {
	var b Baranka
	b.Reset()
	b.Add(1)
	if values := b.Values(); values != "($1)" {
		t.Errorf("unexpected values: %q", values)
	}
}

func TestNewExpression_CopiesArgs(t *testing.T) {
	source := []any{1, 2}
	expression := NewExpression("POINT(%s %s)", source...)
	source[0] = 999

	b := New()
	b.Add(expression)
	source[1] = 999

	if args := b.Args(); !slices.Equal(args, []any{1, 2}) {
		t.Errorf("mutating the source slice changed collected arguments: %v", args)
	}
}

func TestBaranka_Err_RowWidth(t *testing.T) {
	b := New()
	if err := b.Err(); err != nil {
		t.Fatalf("unexpected error for an empty instance: %v", err)
	}

	b.Add(1, NewExpression("POINT(%s %s)", 1.5, 2.5))
	b.Add(2, 3)
	if err := b.Err(); err != nil {
		t.Fatalf("an expression must count as one value, got %v", err)
	}

	b.Add(4)
	b.Add(5, 6, 7)
	err := b.Err()
	if !errors.Is(err, ErrRowWidth) || errors.Is(err, ErrTooManyParameters) {
		t.Fatalf("expected only ErrRowWidth, got %v", err)
	}
	if !strings.Contains(err.Error(), "row 3 has 1, expected 2") {
		t.Errorf("expected the first mismatch to be reported, got %v", err)
	}

	b.Reset()
	b.Add(1)
	if err := b.Err(); err != nil {
		t.Errorf("unexpected error after reset: %v", err)
	}
}

func TestBaranka_Err_ParameterLimit(t *testing.T) {
	fill := func(b *Baranka, n int) {
		for i := range n {
			b.Add(i)
		}
	}

	b := New()
	fill(b, 65535)
	if err := b.Err(); err != nil {
		t.Fatalf("unexpected error at the limit: %v", err)
	}

	b.Add(1)
	if err := b.Err(); !errors.Is(err, ErrTooManyParameters) {
		t.Fatalf("expected ErrTooManyParameters, got %v", err)
	}

	b.Add(1, 2)
	if err := b.Err(); !errors.Is(err, ErrTooManyParameters) || !errors.Is(err, ErrRowWidth) {
		t.Errorf("expected both errors, got %v", err)
	}

	question := New(WithPlaceholderFormat(PlaceholderFormatQuestionMark))
	fill(question, 65536)
	if err := question.Err(); err != nil {
		t.Errorf("the limit must not apply to question marks, got %v", err)
	}
}

func TestBaranka_Add_ExpressionPointer(t *testing.T) {
	inner := NewExpression("ST_Point(%s, %s)", 1.5, 2.5)
	outer := NewExpression("ST_SetSRID(%s, %s)", &inner, 4326)
	inner = NewExpression("changed(%s)", 0) // must not affect outer

	row := []any{7, &outer, (*Expression)(nil)}
	b := New()
	b.Add(row...)

	if values := b.Values(); values != "($1,ST_SetSRID(ST_Point($2, $3), $4),$5)" {
		t.Errorf("unexpected values: %q", values)
	}
	if args := b.Args(); !slices.Equal(args, []any{7, 1.5, 2.5, 4326, nil}) {
		t.Errorf("unexpected args: %v", args)
	}
	if row[1] != &outer {
		t.Error("Add modified the caller's slice")
	}
}

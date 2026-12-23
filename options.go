package baranka

import (
	"fmt"
	"strings"
)

// Option is a configuration function for Baranka.
type Option func(*Baranka)

// applyOptions applies a list of options to a Baranka instance.
func (b *Baranka) applyOptions(opts []Option) {
	for _, opt := range opts {
		opt(b)
	}
}

// WithBlocksLength sets the expected number of blocks for the Baranka instance.
// It panics if length is negative.
func WithBlocksLength(length int) Option {
	if length < 0 {
		panic("baranka: blocks length must be non-negative")
	}

	return func(b *Baranka) {
		b.expectedBlocks = length
	}
}

// PlaceholderFormat specifies the placeholder style for SQL queries.
type PlaceholderFormat byte

const (
	// PlaceholderFormatDollar uses $1, $2, ... (PostgreSQL style).
	PlaceholderFormatDollar PlaceholderFormat = iota
	// PlaceholderFormatQuestionMark uses ?, ?, ... (MySQL/SQLite style).
	PlaceholderFormatQuestionMark
)

// WithPlaceholderFormat sets the placeholder format for the Baranka instance.
func WithPlaceholderFormat(format PlaceholderFormat) Option {
	return func(b *Baranka) {
		switch format {
		case PlaceholderFormatQuestionMark:
			b.placeholderFormat = format
		default:
			b.placeholderFormat = PlaceholderFormatDollar
		}
	}
}

// WithIncludeTemplate sets the template for value blocks (default: "(%s)").
// It panics if the template does not contain exactly one %s or contains any
// other % verb, as either would silently produce invalid SQL.
func WithIncludeTemplate(template string) Option {
	if strings.Count(template, "%s") != 1 || strings.Count(template, "%") != 1 {
		panic(fmt.Sprintf("baranka: include template %q must contain exactly one %%s and no other %% verbs", template))
	}

	return func(b *Baranka) {
		b.template = template
	}
}

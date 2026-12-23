package baranka_test

import (
	"fmt"

	"github.com/kaatinga/baranka"
)

// Options can be collected conditionally outside the package.
func ExampleOption() {
	mysql := true

	var opts []baranka.Option
	if mysql {
		opts = append(opts, baranka.WithPlaceholderFormat(baranka.PlaceholderFormatQuestionMark))
	}

	b := baranka.New(opts...)
	b.Add(1, "foo")
	fmt.Println(b.Values())
	// Output: (?,?)
}

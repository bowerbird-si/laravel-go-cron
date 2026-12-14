package cron_test

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-cron"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	fmt.Println(cron.Version != "")
	// Output: true
}

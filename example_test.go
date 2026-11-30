package main_test

import (
	"fmt"

	"mcat/internal/doc"
)

func Example() {
	fmt.Println(doc.Supported("README.md"))
	fmt.Println(doc.Slug("Getting Started"))
	// Output:
	// true
	// getting-started
}

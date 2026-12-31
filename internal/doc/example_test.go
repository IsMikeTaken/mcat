package doc_test

import (
	"fmt"

	"github.com/IsMikeTaken/mcat/internal/doc"
)

func Example() {
	fmt.Println(doc.Supported("README.md"))
	fmt.Println(doc.Slug("Getting Started"))
	// Output:
	// true
	// getting-started
}

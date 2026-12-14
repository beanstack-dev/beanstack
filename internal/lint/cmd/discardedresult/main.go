package main

import (
	"beanstack/internal/lint/discardedresult"

	"golang.org/x/tools/go/analysis/singlechecker"
)

func main() {
	singlechecker.Main(discardedresult.Analyzer)
}

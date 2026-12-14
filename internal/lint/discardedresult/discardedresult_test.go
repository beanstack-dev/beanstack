package discardedresult_test

import (
	"beanstack/internal/lint/discardedresult"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestReportsDiscardedResultsOfTheModulesOwnFunctions(t *testing.T) {
	t.Parallel()

	// act
	analysistest.Run(t, analysistest.TestData(), discardedresult.Analyzer, "example.com/a")
}

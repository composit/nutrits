package ai

import (
	"strings"
	"testing"
)

func TestSelectActionGroup_NutritionLambdaPicksNewSchema(t *testing.T) {
	t.Parallel()
	name, _, schema := selectActionGroup("arn:aws:lambda:us-east-1:111:function:nutrits-staging-nutrition-mcp")
	if !strings.Contains(name, "Nutrition") {
		t.Errorf("name=%q", name)
	}
	if !strings.Contains(schema, `"operationId": "lookupByBarcode"`) {
		t.Errorf("schema does not look like the nutrition schema")
	}
}

func TestSelectActionGroup_USDALambdaKeepsOldSchema(t *testing.T) {
	t.Parallel()
	name, _, schema := selectActionGroup("arn:aws:lambda:us-east-1:111:function:nutrits-prod-usda-nutrition-mcp")
	if !strings.Contains(name, "USDA") {
		t.Errorf("name=%q", name)
	}
	if !strings.Contains(schema, `"operationId": "searchFoods"`) {
		t.Errorf("schema does not look like the USDA schema")
	}
}

// TestSelectActionGroup_UnrecognizedSuffix_FallsBackToUSDA verifies that an ARN
// with an unrecognized function name suffix defaults to the legacy USDA action
// group rather than producing an error or an empty response.
func TestSelectActionGroup_UnrecognizedSuffix_FallsBackToUSDA(t *testing.T) {
	t.Parallel()
	name, desc, schema := selectActionGroup("arn:aws:lambda:us-east-1:111111:function:something-else")
	if !strings.Contains(name, "USDA") {
		t.Errorf("name=%q: expected USDA fallback", name)
	}
	if !strings.Contains(desc, "USDA") {
		t.Errorf("description=%q: expected USDA fallback", desc)
	}
	if !strings.Contains(schema, `"operationId": "searchFoods"`) {
		t.Errorf("schema does not look like the USDA schema; got prefix: %.80s", schema)
	}
}

// TestSelectActionGroup_NutritionInPath_NotSuffix_FallsBackToUSDA documents that
// selectActionGroup matches by HasSuffix on the full ARN string. An ARN whose
// function name starts with "nutrition-mcp" but does not end with it will NOT
// match the nutrition branch and must fall back to USDA.
//
// Matching strategy: strings.HasSuffix(lambdaARN, "-nutrition-mcp") is used
// because the function name occupies the final segment of the ARN. Prefix
// matches would be ambiguous when naming conventions are extended in the future.
func TestSelectActionGroup_NutritionInPath_NotSuffix_FallsBackToUSDA(t *testing.T) {
	t.Parallel()
	// "nutrition-mcp" appears at the start of the function name, not the end.
	name, desc, schema := selectActionGroup("arn:aws:lambda:us-east-1:111111:function:nutrition-mcp-prefix")
	if !strings.Contains(name, "USDA") {
		t.Errorf("name=%q: HasSuffix should NOT have matched; expected USDA fallback", name)
	}
	if !strings.Contains(desc, "USDA") {
		t.Errorf("description=%q: expected USDA fallback", desc)
	}
	if !strings.Contains(schema, `"operationId": "searchFoods"`) {
		t.Errorf("schema does not look like the USDA schema; got prefix: %.80s", schema)
	}
}

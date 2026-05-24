package prompt

import "testing"

func TestFallbackRules_DefaultVariantsAreNotAllEqual(t *testing.T) {
	out := fallbackRules(RulesRequest{Variants: 3, MaxChars: 600})
	if len(out) != 3 {
		t.Fatalf("expected 3 variants, got %d", len(out))
	}

	seen := map[string]struct{}{}
	for _, v := range out {
		seen[v] = struct{}{}
	}
	if len(seen) < 2 {
		t.Fatalf("expected at least 2 unique variants, got %d", len(seen))
	}
}

func TestSanitizeRuleVariants_DetectsDuplicates(t *testing.T) {
	_, issues := sanitizeRuleVariants([]string{"ABC", "abc", "def"}, 3, 600)
	if len(issues) == 0 {
		t.Fatalf("expected issues, got none")
	}

	found := false
	for _, issue := range issues {
		if issue == "duplicate_variant_1_2" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected duplicate_variant_1_2 issue, got %v", issues)
	}
}


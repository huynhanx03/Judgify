package constant

import "testing"

func TestIdentityRequiredSystemAttributeCatalogIsDefensiveCopy(t *testing.T) {
	attributes := RequiredSystemAttributeCatalog()
	if len(attributes) != 4 {
		t.Fatalf("catalog length = %d, want 4", len(attributes))
	}
	if attributes[0].ID != AttributeIDLastName {
		t.Fatalf("first attribute id = %q, want %q", attributes[0].ID, AttributeIDLastName)
	}

	attributes[0].Label = "mutated"
	attribute, ok := RequiredSystemAttribute(AttributeIDLastName)
	if !ok || attribute.Label != "Họ" {
		t.Fatalf("catalog mutation leaked into required attribute: %#v, found=%t", attribute, ok)
	}
}

func TestProblemConstantsRemainDomainScoped(t *testing.T) {
	if ProblemObjProblem != "problem" || ProblemObjDifficulty != "difficulty" {
		t.Fatalf("problem object constants changed: %q / %q", ProblemObjProblem, ProblemObjDifficulty)
	}
	if ProblemCacheTTL <= 0 {
		t.Fatalf("problem cache TTL = %s, want positive", ProblemCacheTTL)
	}
}

func TestSubmissionConstantsRemainDomainScoped(t *testing.T) {
	if SubmissionObjSubmission != "submission" || SubmissionObjProblem != "problem" {
		t.Fatalf("submission object constants changed: %q / %q", SubmissionObjSubmission, SubmissionObjProblem)
	}
}

func TestContestConstantsRemainDomainScoped(t *testing.T) {
	if ContestStatusRunning != "running" || ContestObjContest != "contest" {
		t.Fatalf("contest constants changed: %q / %q", ContestStatusRunning, ContestObjContest)
	}
}

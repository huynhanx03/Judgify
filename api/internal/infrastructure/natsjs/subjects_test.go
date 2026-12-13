package natsjs

import "testing"

func TestEventAndParkingSubjectsStayInOwnedNamespaces(t *testing.T) {
	if got, want := EventSubject("problem.solve_status_changed.v1"), "judgify.events.problem.solve_status_changed.v1"; got != want {
		t.Fatalf("EventSubject() = %q, want %q", got, want)
	}
	if got, want := ParkingSubject("solve-reward"), "judgify.parking.solve-reward"; got != want {
		t.Fatalf("ParkingSubject() = %q, want %q", got, want)
	}
	if got, want := JobDispatchSubject(), "judgify.jobs.dispatch.requested"; got != want {
		t.Fatalf("JobDispatchSubject() = %q, want %q", got, want)
	}
}

func TestSubjectsRejectUntrustedNATSWildcards(t *testing.T) {
	for _, value := range []string{"", " events.v1", "a..b", "a.>", "a.*", "UPPER.v1"} {
		if got := EventSubject(value); got != "" {
			t.Errorf("EventSubject(%q) = %q, want rejection", value, got)
		}
		if got := ParkingSubject(value); got != "" {
			t.Errorf("ParkingSubject(%q) = %q, want rejection", value, got)
		}
	}
}

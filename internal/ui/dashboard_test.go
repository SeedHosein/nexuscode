package ui

import (
	"strings"
	"testing"
)

func TestDashboardRunFeedbackContract(t *testing.T) {
	for _, want := range []string{`<label for="prompt">`, `id="run-status" role="status"`, `id="cancel"`, "AbortController", "if (!resp.ok)", "catch (error)", "finally", "prompt.trim()", "reader.releaseLock()", "aria-busy"} {
		if !strings.Contains(WebIndex, want) {
			t.Errorf("dashboard run feedback missing %q", want)
		}
	}
}

func TestDashboardLoadingAndLayoutContract(t *testing.T) {
	for _, want := range []string{"grid-template-areas", "minmax(0, 1fr)", "min-width:0", "overflow-wrap:anywhere", "Loading sessions", "Loading agents", "Loading skills", "catch (error)", "response.ok"} {
		if !strings.Contains(WebIndex, want) {
			t.Errorf("dashboard loading/layout missing %q", want)
		}
	}
}

func TestDashboardStatusAndEmptyStates(t *testing.T) {
	for _, want := range []string{`<summary>View health JSON</summary>`, `id="health-summary"`, `id="connection"`, "No sessions yet", "No agents available", "No skills available", "dataset.state", "white-space:pre-wrap", `aria-labelledby="conversation-title"`} {
		if !strings.Contains(WebIndex, want) {
			t.Errorf("dashboard status/empty state missing %q", want)
		}
	}
}

func TestDashboardNamesAreTextOnly(t *testing.T) {
	if strings.Contains(WebIndex, ".innerHTML") {
		t.Fatal("dashboard must not interpret API names as HTML")
	}
	for _, want := range []string{"document.createElement('li')", "item.textContent =", "replaceChildren"} {
		if !strings.Contains(WebIndex, want) {
			t.Errorf("safe list rendering missing %q", want)
		}
	}
}

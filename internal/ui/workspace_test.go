package ui

import (
	"strings"
	"testing"
)

func TestWorkspaceLandmarkLabelSurvivesConversationReset(t *testing.T) {
	if !strings.Contains(WebIndex, `<main class="main" aria-labelledby="conversation-title">`) {
		t.Fatal("main landmark must reference persistent toolbar title, not removable welcome")
	}
}

func TestWorkspaceInspectorLayoutAndPermissionHelp(t *testing.T) {
	for _, want := range []string{`.config-grid>div{grid-column:1/-1}`, `id="permission-help"`, `aria-describedby="permission-help"`, `.message-body pre`, `id="sidebar-resources"`} {
		if !strings.Contains(WebIndex, want) {
			t.Errorf("missing workspace contract %s", want)
		}
	}
	if strings.Contains(WebIndex, "innerHTML") {
		t.Fatal("message rendering must use safe DOM")
	}
}

func TestWorkspaceConversationShell(t *testing.T) {
	for _, want := range []string{`id="transcript"`, `id="new-conversation"`, `id="sidebar-toggle"`, `id="inspector"`, `id="project-root"`, `id="conversation-title"`, `id="appearance"`, `height:100dvh`} {
		if !strings.Contains(WebIndex, want) {
			t.Errorf("conversation shell missing %q", want)
		}
	}
	if strings.Contains(WebIndex, "What will you build next?") {
		t.Error("workspace must not use dashboard hero")
	}
}

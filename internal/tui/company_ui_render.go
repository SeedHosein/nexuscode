package tui

// Rendering helpers for the Company surface: compact counters, semantic
// status styling, and header composition shared by the graph, chat and
// sidebar panels. Kept apart from layout/input logic in company.go.

import (
	"fmt"
	"strings"
)

// companyTokenCount formats a token total compactly for dense headers.
func companyTokenCount(n int) string {
	switch {
	case n <= 0:
		return ""
	case n < 1000:
		return fmt.Sprintf("%d tok", n)
	case n < 1000000:
		return fmt.Sprintf("%.1fk tok", float64(n)/1000)
	default:
		return fmt.Sprintf("%.1fM tok", float64(n)/1000000)
	}
}

// companyStatusStyle colors a status label without changing its glyph.
func companyStatusStyle(p palette, label string) string {
	switch label {
	case "done", "running":
		return p.ok(label)
	case "failed":
		return p.err(label)
	case "permission":
		return p.phase(label)
	case "paused", "waiting", "waiting for children":
		return p.warn(label)
	case "waiting for prompt":
		return p.accent(label)
	default:
		return p.dim(label)
	}
}

// companyShortStatus keeps tree rows narrow while the inspector keeps the
// full explanation.
func companyShortStatus(label string) string {
	switch label {
	case "waiting for children":
		return "waiting"
	case "waiting for prompt":
		return "idle"
	}
	return label
}

// companyShortModel trims the route to the model name for dense tree rows;
// the inspector shows provider and model in full.
func companyShortModel(provider, model string) string {
	model = strings.TrimSpace(model)
	provider = strings.TrimSpace(provider)
	if model == "" {
		return provider
	}
	return model
}

// companyHeaderLine joins a left title and right status summary into exactly
// w visible cells. Unlike fitLeftRight it keeps the summary when space is
// tight by truncating the title first, then the summary.
func companyHeaderLine(left, right string, w int) string {
	lw, rw := visibleLen(left), visibleLen(right)
	if lw+rw+1 <= w {
		return left + strings.Repeat(" ", w-lw-rw) + right
	}
	if right == "" {
		return truncVisible(left, w)
	}
	if rw > w-14 {
		right = truncVisible(right, maxInt(1, w-14))
		rw = visibleLen(right)
	}
	left = truncVisible(left, maxInt(1, w-rw-1))
	lw = visibleLen(left)
	return left + strings.Repeat(" ", maxInt(0, w-lw-rw)) + right
}

// wrapAll splits s into physical rows that fit w visible cells.
func wrapAll(s string, w int) []string {
	if w < 4 {
		w = 4
	}
	return strings.Split(wrapVisible(s, w), "\n")
}

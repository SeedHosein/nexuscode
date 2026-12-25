package tui

import "testing"

const testFrameStart = "\x1b[H\x1b[2J"

func TestFrameDiffShorterHeader(t *testing.T) {
	var d frameDiff
	const tail = "\r\nbody\x1b[K\r\ninput\x1b[K\r\nhints\x1b[K"
	const cursor = "\x1b[3;6H\x1b[?25h"
	frame := testFrameStart + "original" + tail + cursor
	if got := d.paint(frame, 40, 4); got != "\x1b[Horiginal\x1b[K"+tail+cursor {
		t.Fatalf("first paint: %q", got)
	}
	if got := d.paint(frame, 40, 4); got != "" {
		t.Fatalf("idle paint: %q", got)
	}
	if got := d.paint(testFrameStart+"界"+tail+cursor, 40, 4); got != "\x1b[?25l\x1b[1;1H界\x1b[K"+cursor {
		t.Fatalf("header update: %q", got)
	}
}

func TestFrameDiffCompanyTabs(t *testing.T) {
	var d frameDiff
	const start = testFrameStart + "Company\r\n\x1b[K"
	const end = "\r\nstatus\x1b[K\r\nhint\x1b[K"
	d.paint(start+"long tab name"+end, 80, 4)
	const tab = "\x1b[7mTab\x1b[0m"
	if got := d.paint(start+tab+end, 80, 4); got != "\x1b[2;1H"+tab+"\x1b[K" {
		t.Fatalf("must not erase before writing tabs: %q", got)
	}
}

func TestFrameDiffMiniResize(t *testing.T) {
	var d frameDiff
	const body = "Company\x1b[K\r\ntext\x1b[K\r\n\x1b[K\r\nhint\x1b[K"
	for _, size := range [][2]int{{22, 4}, {24, 4}, {24, 5}, {24, 4}} {
		frame := body
		if size[1] == 5 {
			frame += "\r\nmore\x1b[K"
		}
		if got := d.paint(testFrameStart+frame, size[0], size[1]); got != "\x1b[H"+frame {
			t.Fatalf("resize %v: %q", size, got)
		}
	}
	if got := d.paint(testFrameStart+"Company\x1b[K\r\n\x1b[K\r\n\x1b[K\r\nhint\x1b[K", 24, 4); got != "\x1b[2;1H\x1b[K" {
		t.Fatalf("empty mini row: %q", got)
	}
}

func TestFrameDiffCursorOnly(t *testing.T) {
	var d frameDiff
	const frame = testFrameStart + "input\x1b[K\r\nhint\x1b[K"
	d.paint(frame+"\x1b[?25l", 40, 2)
	for _, cursor := range []string{"\x1b[1;4H\x1b[?25h", "\x1b[1;5H\x1b[?25h", "\x1b[?25l"} {
		if got := d.paint(frame+cursor, 40, 2); got != cursor {
			t.Fatalf("cursor only: %q, want %q", got, cursor)
		}
		if got := d.paint(frame+cursor, 40, 2); got != "" {
			t.Fatalf("idle cursor: %q", got)
		}
	}
}

func TestFrameDiffShortFrame(t *testing.T) {
	var d frameDiff
	d.paint(testFrameStart+"first\r\nold\r\nhints", 20, 3)
	if got := d.paint(testFrameStart+"first", 20, 3); got != "\x1b[2;1H\x1b[K\x1b[3;1H\x1b[K" {
		t.Fatalf("missing row erasures: %q", got)
	}
	if got := d.paint(testFrameStart+"first", 20, 3); got != "" {
		t.Fatalf("idle: %q", got)
	}
}

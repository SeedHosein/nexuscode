package tui

import "strings"

func (cv *companyView) pane() int {
	if cv.focus == 2 {
		return cv.previous
	}
	return cv.focus
}
func (cv *companyView) index() int {
	if cv.split && cv.pane() == 1 {
		return cv.paneB
	}
	return cv.active
}
func (cv *companyView) activeTab() string {
	if len(cv.tabs) == 0 {
		return companyGraphTab
	}
	return cv.tabs[cv.index()]
}
func (cv *companyView) currentTarget() string {
	if cv.focus == 2 {
		if cv.sideSel < len(cv.perms) {
			return cv.perms[cv.sideSel].Node
		}
		return ""
	}
	if id := cv.activeTab(); id != companyGraphTab {
		return id
	}
	if cv.graphSel < len(cv.graphRows) {
		return cv.graphRows[cv.graphSel].id
	}
	return ""
}
func (cv *companyView) park() {
	if !cv.typing {
		return
	}
	if cv.drafts == nil {
		cv.drafts = map[string][]rune{}
	}
	cv.drafts[cv.typingTo] = cv.input
	cv.typing = false
	cv.input = nil
}
func (cv *companyView) focusPane(i int) {
	cv.park()
	cv.focus = i
	if i != 2 && cv.activeTab() != companyGraphTab && len(cv.drafts[cv.activeTab()]) > 0 {
		cv.beginTyping(cv.activeTab())
	}
}
func (cv *companyView) selectTab(i int) {
	if i < 0 || i >= len(cv.tabs) {
		return
	}
	p := cv.pane()
	switch {
	case cv.split && i == cv.paneB:
		p = 1
	case i == cv.active:
		p = 0
	case p == 1:
		cv.paneB = i
	default:
		cv.active = i
	}
	cv.focusPane(p)
}
func (cv *companyView) openTab(id string) {
	for i, v := range cv.tabs {
		if v == id {
			cv.selectTab(i)
			return
		}
	}
	if cv.st.Nodes[id] != nil {
		cv.tabs = append(cv.tabs, id)
		cv.selectTab(len(cv.tabs) - 1)
	}
}
func (cv *companyView) closeTab(i int) {
	if i <= 0 || i >= len(cv.tabs) {
		return
	}
	cv.park()
	if cv.split && (cv.active == i || cv.paneB == i) {
		if cv.active == i {
			cv.active = cv.paneB
			cv.scrollA, cv.scrollB = cv.scrollB, cv.scrollA
		}
		cv.split = false
	}
	cv.tabs = append(cv.tabs[:i], cv.tabs[i+1:]...)
	if cv.active == i {
		cv.active = 0
	} else if cv.active > i {
		cv.active--
	}
	if cv.paneB >= i {
		cv.paneB--
	}
	cv.focusPane(0)
}
func (cv *companyView) toggleSplit() {
	if cv.split {
		if cv.focus == 1 {
			cv.active = cv.paneB
			cv.scrollA, cv.scrollB = cv.scrollB, cv.scrollA
		}
		cv.split = false
		cv.focusPane(0)
		return
	}
	if cv.active == 0 && cv.currentTarget() != "" {
		id := cv.currentTarget()
		cv.openTab(id)
		cv.paneB = cv.active
		cv.selectTab(0)
	} else {
		cv.paneB = len(cv.tabs) - 1
		if cv.active == cv.paneB {
			cv.paneB--
		}
	}
	cv.split = cv.paneB >= 0 && cv.paneB != cv.active
}
func (cv *companyView) sidebar() {
	if cv.live == nil {
		return
	}
	if cv.focus == 2 {
		cv.sideOpen = false
		cv.focusPane(cv.previous)
		return
	}
	cv.sideOpen = true
	cv.previous = cv.focus
	cv.focusPane(2)
}
func (cv *companyView) keyByte(b byte) {
	if cv.confirm != "" {
		action := cv.confirm
		cv.confirm = ""
		if b == 'y' || b == 'Y' {
			if action == "Quit" {
				cv.quit = true
			} else {
				cv.deliver()
			}
		}
		return
	}
	if b == 17 {
		cv.confirm = "Quit"
		return
	}
	if cv.picker.open {
		switch b {
		case 5, 3, 27:
			cv.closePicker()
		case 21:
			cv.picker.scrollText(-8)
		case 4:
			cv.picker.scrollText(8)
		}
		return
	}
	switch b {
	case 2, 16:
		cv.sidebar()
		return
	}
	if b == 3 && !cv.typing {
		if id := cv.currentTarget(); cv.live != nil && id != "" {
			if err := cv.live.StopNode(id); err != nil {
				cv.logf("%v", err)
			} else {
				cv.logf("stop requested: %s and subtree", cv.name(id))
			}
		}
		return
	}
	if cv.focus == 2 {
		switch b {
		case 27, 9, 6:
			cv.focusPane(cv.previous)
		case 'q':
			cv.confirm = "Quit"
		case 'a', 'l', 'd', 13, 10:
			if cv.live != nil && cv.sideSel < len(cv.perms) {
				if b == 13 || b == 10 {
					b = 'a'
				}
				req := cv.perms[cv.sideSel]
				if b == 'l' && !req.CanRemember {
					return
				}
				cv.live.DecidePerm(req.ID, string(b))
				cv.perms = cv.live.PendingPerms()
				cv.sideSel = maxInt(0, minInt(cv.sideSel, len(cv.perms)-1))
			}
		}
		return
	}
	switch b {
	case 23:
		cv.closeTab(cv.index())
		return
	case 19:
		cv.toggleSplit()
		return
	case 9, 6:
		if cv.split {
			cv.focusPane(1 - cv.focus)
		} else {
			cv.selectTab((cv.active + 1) % len(cv.tabs))
		}
		return
	case 5:
		cv.toggleDetail()
		return
	}
	if cv.typing {
		switch b {
		case 27, 3:
			cv.park()
		case 13, 10:
			cv.sendInput()
		case 127, 8:
			if n := len(cv.input); n > 0 {
				cv.input = cv.input[:n-1]
			}
		default:
			if b >= 32 {
				cv.input = append(cv.input, rune(b))
			}
		}
		return
	}
	switch b {
	case 'q':
		cv.confirm = "Quit"
	case 'i', 'm':
		if cv.live != nil {
			cv.beginTyping(cv.currentTarget())
		}
	case 'b':
		if cv.live != nil {
			cv.beginTyping("all")
		}
	case 'v':
		cv.toggleSplit()
	case 'g':
		cv.selectTab(0)
	case '1', '2', '3', '4', '5', '6', '7', '8', '9':
		cv.selectTab(int(b - '1'))
	case 'a', 13, 10:
		if cv.activeTab() == companyGraphTab {
			cv.openTab(cv.currentTarget())
		}
	case 127, 8:
		cv.closeTab(cv.index())
	case 27:
		if cv.split {
			cv.toggleSplit()
		} else {
			cv.sideOpen = false
		}
	}
}
func (cv *companyView) sendInput() {
	if cv.typingTo == "all" && strings.TrimSpace(string(cv.input)) != "" {
		cv.confirm = "Broadcast"
		return
	}
	cv.deliver()
}

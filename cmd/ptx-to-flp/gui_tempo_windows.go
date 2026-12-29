package main

// The "two tempos found" window: a modal, dark dialog with one card per choice.

import (
	"fmt"
	"syscall"
	"unsafe"

	"github.com/alengaa/ptx-to-flp/internal/ptx"
)

var (
	pGetWindowRect = user32.NewProc("GetWindowRect")
	pDestroyWindow = user32.NewProc("DestroyWindow")
	pSetForeground = user32.NewProc("SetForegroundWindow")
)

const tempoDlgClass = "PTXToFLPTempoDlg"

var td struct {
	registered bool
	hwnd       uintptr
	res        *ptx.Result
	cards      [2]rect
	hover      int
	pressed    int
	manual     bool
	done       bool
	title, sub rect
	foot       rect
	fBig       uintptr
}

// askTempoChoice shows the window and returns true when the manually set tempo was chosen.
func askTempoChoice(res *ptx.Result) (manual bool) {
	inst, _, _ := pGetModuleHandleW.Call(0)
	if !td.registered {
		cur, _, _ := pLoadCursorW.Call(0, idcArrow)
		wc := wndClassEx{lpfnWndProc: syscall.NewCallback(tempoDlgProc), hInstance: inst, hCursor: cur, lpszClassName: u16(tempoDlgClass)}
		wc.cbSize = uint32(unsafe.Sizeof(wc))
		pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		td.registered = true
		td.fBig = makeFont("Segoe UI", 16, 700)
	}
	td.res, td.hover, td.pressed, td.manual, td.done = res, -1, -1, true, false

	w, h := scale(580), scale(330)
	var mr rect
	pGetWindowRect.Call(hMain, uintptr(unsafe.Pointer(&mr)))
	x := int(mr.left) + (int(mr.right-mr.left)-w)/2
	y := int(mr.top) + (int(mr.bottom-mr.top)-h)/3
	// WS_POPUP, tool window (no taskbar button)
	td.hwnd, _, _ = pCreateWindowExW.Call(0x00000080, uintptr(unsafe.Pointer(u16(tempoDlgClass))), 0,
		0x80000000, uintptr(x), uintptr(y), uintptr(w), uintptr(h), hMain, 0, inst, 0)
	darkTitleBar(td.hwnd)
	tempoDlgLayout()
	pEnableWindow.Call(hMain, 0)
	pShowWindow.Call(td.hwnd, swShow)
	pSetForeground.Call(td.hwnd)
	pSetFocus.Call(td.hwnd)
	for !td.done {
		var m msgT
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	pEnableWindow.Call(hMain, 1)
	pDestroyWindow.Call(td.hwnd)
	pSetForeground.Call(hMain)
	return td.manual
}

func tempoDlgLayout() {
	var rc rect
	pGetClientRect.Call(td.hwnd, uintptr(unsafe.Pointer(&rc)))
	w := int(rc.right)
	m := scale(28)
	td.title = rect{int32(m), int32(scale(24)), int32(w - m), int32(scale(58))}
	td.sub = rect{int32(m), int32(scale(60)), int32(w - m), int32(scale(104))}
	gap := scale(16)
	cw := (w - 2*m - gap) / 2
	ch := scale(150)
	top := scale(118)
	td.cards[0] = rect{int32(m), int32(top), int32(m + cw), int32(top + ch)}
	td.cards[1] = rect{int32(m + cw + gap), int32(top), int32(m + cw + gap + cw), int32(top + ch)}
	td.foot = rect{int32(m), int32(top + ch + scale(14)), int32(w - m), int32(top + ch + scale(40))}
}

func tempoDlgPaint(dc uintptr, w, h int) {
	fillRc(dc, rect{0, 0, int32(w), int32(h)}, colBg)
	rrect(dc, rect{0, 0, int32(w), int32(h)}, 0, colBg, colBorder)
	drawText(dc, "Two different tempos found", td.title, dtLeft|dtVCenter|dtSingleLine, fTitle, colText)
	drawText(dc, "This session has tempo automation and a manually set tempo. Which one should the FLP use?",
		td.sub, dtLeft|0x10, fSub, colMuted) // 0x10 = DT_WORDBREAK

	r := td.res
	auto := autoValue(r)
	autoLines := fmt.Sprintf("%d tempo events in the tempo ruler\nThe FLP gets the same tempo changes", len(r.Events))
	if len(r.Events) == 1 {
		autoLines = "A constant tempo from the tempo ruler"
	}
	cards := [2]struct{ tag, value, desc string }{
		{"TEMPO AUTOMATION", auto, autoLines},
		{"MANUALLY SET TEMPO", ptx.FormatBPM(r.Manual) + " BPM", "The tempo typed in by hand\nThe FLP gets one constant tempo"},
	}
	for i, c := range cards {
		fill, border := colPanel, colBorder
		if i == td.pressed {
			fill, border = colBtnP, colAccentP
		} else if i == td.hover {
			fill, border = colBtnH, colAccent
		}
		rrect(dc, td.cards[i], 14, fill, border)
		in := td.cards[i]
		in.left += int32(scale(18))
		in.right -= int32(scale(14))
		tag := in
		tag.top += int32(scale(16))
		tag.bottom = tag.top + int32(scale(18))
		drawText(dc, c.tag, tag, dtLeft|dtVCenter|dtSingleLine, fSmall, colMuted)
		val := in
		val.top += int32(scale(42))
		val.bottom = val.top + int32(scale(40))
		drawText(dc, c.value, val, dtLeft|dtVCenter|dtSingleLine|dtEllipsis, td.fBig, colText)
		desc := in
		desc.top += int32(scale(92))
		desc.bottom = td.cards[i].bottom - int32(scale(10))
		drawText(dc, c.desc, desc, dtLeft|0x10, fSub, colMuted)
	}
	drawText(dc, "Click a card to choose.   Esc = manually set tempo", td.foot, dtLeft|dtVCenter|dtSingleLine, fSub, colMuted)
}

func autoValue(r *ptx.Result) string {
	if len(r.Events) == 1 {
		return ptx.FormatBPM(r.Events[0].BPM) + " BPM"
	}
	first, last := ptx.FormatBPM(r.Events[0].BPM), ptx.FormatBPM(r.Events[len(r.Events)-1].BPM)
	return first + " → " + last + " BPM"
}

func tempoDlgHit(lparam uintptr) int {
	x, y := int32(int16(lparam&0xffff)), int32(int16((lparam>>16)&0xffff))
	for i, c := range td.cards {
		if x >= c.left && x < c.right && y >= c.top && y < c.bottom {
			return i
		}
	}
	return -1
}

func tempoDlgProc(hwnd, msg, wparam, lparam uintptr) uintptr {
	switch uint32(msg) {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		paintBuffered(hwnd, tempoDlgPaint)
		return 0
	case wmMouseMove:
		if i := tempoDlgHit(lparam); i != td.hover {
			td.hover = i
			pInvalidate.Call(hwnd, 0, 0)
		}
		return 0
	case wmSetCursor:
		if td.hover >= 0 {
			c, _, _ := pLoadCursorW.Call(0, 32649)
			pSetCursor.Call(c)
			return 1
		}
	case wmLButtonDown:
		td.pressed = tempoDlgHit(lparam)
		pSetCapture.Call(hwnd)
		pInvalidate.Call(hwnd, 0, 0)
		return 0
	case wmLButtonUp:
		p := td.pressed
		td.pressed = -1
		pRelCapture.Call()
		if p >= 0 && tempoDlgHit(lparam) == p {
			td.manual = p == 1
			td.done = true
		}
		pInvalidate.Call(hwnd, 0, 0)
		return 0
	case 0x0100: // WM_KEYDOWN
		if wparam == 0x1B || wparam == 0x0D { // Esc / Enter: the manually set tempo
			td.manual, td.done = true, true
		}
		return 0
	case 0x0010: // WM_CLOSE
		td.manual, td.done = true, true
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, msg, wparam, lparam)
	return r
}

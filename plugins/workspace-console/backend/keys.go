package main

import (
	"strings"
	"unicode"

	"charm.land/cvt"
)

var keyNames = map[string]rune{
	"enter": cvt.KeyEnter, "tab": cvt.KeyTab, "escape": cvt.KeyEscape, "space": cvt.KeySpace,
	"backspace": cvt.KeyBackspace, "delete": cvt.KeyDelete, "insert": cvt.KeyInsert,
	"up": cvt.KeyUp, "down": cvt.KeyDown, "left": cvt.KeyLeft, "right": cvt.KeyRight,
	"home": cvt.KeyHome, "end": cvt.KeyEnd, "page_up": cvt.KeyPgUp, "page_down": cvt.KeyPgDown,
	"f1": cvt.KeyF1, "f2": cvt.KeyF2, "f3": cvt.KeyF3, "f4": cvt.KeyF4, "f5": cvt.KeyF5, "f6": cvt.KeyF6,
	"f7": cvt.KeyF7, "f8": cvt.KeyF8, "f9": cvt.KeyF9, "f10": cvt.KeyF10, "f11": cvt.KeyF11, "f12": cvt.KeyF12,
}

var keyModifiers = map[string]cvt.KeyMod{"ctrl": cvt.ModCtrl, "alt": cvt.ModAlt, "shift": cvt.ModShift}

// parseKey reads a key such as g, page_up or ctrl+c.
func parseKey(name string) (cvt.KeyPressEvent, bool) {
	var key cvt.KeyPressEvent
	rest := name
	for {
		held, pressed, combined := strings.Cut(rest, "+")
		if !combined || held == "" || pressed == "" {
			break
		}
		modifier, known := keyModifiers[strings.ToLower(held)]
		if !known {
			return key, false
		}
		key.Mod |= modifier
		rest = pressed
	}
	if code, named := keyNames[strings.ToLower(rest)]; named {
		key.Code = code
		return key, true
	}
	character := []rune(rest)
	if len(character) != 1 || !unicode.IsGraphic(character[0]) {
		return key, false
	}
	key.Code = character[0]
	if key.Mod&cvt.ModShift != 0 {
		key.Code, key.Mod = unicode.ToUpper(key.Code), key.Mod&^cvt.ModShift
	}
	if key.Mod&cvt.ModCtrl != 0 {
		key.Code = unicode.ToLower(key.Code)
	}
	return key, true
}

package input

import "github.com/hajimehoshi/ebiten/v2"

// Ghostty key codes from libghostty-vt key/event.h.
const (
	KeyBackquote    = 1
	KeyBackslash    = 2
	KeyBracketLeft  = 3
	KeyBracketRight = 4
	KeyComma        = 5
	KeyDigit0       = 6
	KeyA            = 20
	KeyMinus        = 46
	KeyPeriod       = 47
	KeyQuote        = 48
	KeySemicolon    = 49
	KeySlash        = 50
	KeyBackspace    = 53
	KeyEnter        = 58
	KeySpace        = 63
	KeyTab          = 64
	KeyDelete       = 68
	KeyEnd          = 69
	KeyHome         = 71
	KeyInsert       = 72
	KeyPageDown     = 73
	KeyPageUp       = 74
	KeyArrowDown    = 75
	KeyArrowLeft    = 76
	KeyArrowRight   = 77
	KeyArrowUp      = 78
	KeyEscape       = 120
	KeyF1           = 121
)

const (
	ModShift = 1 << 0
	ModCtrl  = 1 << 1
	ModAlt   = 1 << 2
	ModSuper = 1 << 3
)

// MapEbitenKey converts an Ebiten key to a libghostty physical key code.
func MapEbitenKey(k ebiten.Key) (int, bool) {
	switch k {
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter:
		return KeyEnter, true
	case ebiten.KeyBackspace:
		return KeyBackspace, true
	case ebiten.KeyTab:
		return KeyTab, true
	case ebiten.KeyEscape:
		return KeyEscape, true
	case ebiten.KeySpace:
		return KeySpace, true
	case ebiten.KeyUp:
		return KeyArrowUp, true
	case ebiten.KeyDown:
		return KeyArrowDown, true
	case ebiten.KeyLeft:
		return KeyArrowLeft, true
	case ebiten.KeyRight:
		return KeyArrowRight, true
	case ebiten.KeyHome:
		return KeyHome, true
	case ebiten.KeyEnd:
		return KeyEnd, true
	case ebiten.KeyPageUp:
		return KeyPageUp, true
	case ebiten.KeyPageDown:
		return KeyPageDown, true
	case ebiten.KeyInsert:
		return KeyInsert, true
	case ebiten.KeyDelete:
		return KeyDelete, true
	case ebiten.KeyF1:
		return KeyF1, true
	case ebiten.KeyF2:
		return KeyF1 + 1, true
	case ebiten.KeyF3:
		return KeyF1 + 2, true
	case ebiten.KeyF4:
		return KeyF1 + 3, true
	case ebiten.KeyF5:
		return KeyF1 + 4, true
	case ebiten.KeyF6:
		return KeyF1 + 5, true
	case ebiten.KeyF7:
		return KeyF1 + 6, true
	case ebiten.KeyF8:
		return KeyF1 + 7, true
	case ebiten.KeyF9:
		return KeyF1 + 8, true
	case ebiten.KeyF10:
		return KeyF1 + 9, true
	case ebiten.KeyF11:
		return KeyF1 + 10, true
	case ebiten.KeyF12:
		return KeyF1 + 11, true
	}
	if k >= ebiten.KeyA && k <= ebiten.KeyZ {
		return KeyA + int(k-ebiten.KeyA), true
	}
	if k >= ebiten.Key0 && k <= ebiten.Key9 {
		return KeyDigit0 + int(k-ebiten.Key0), true
	}
	return 0, false
}

// CharacterMeta returns the unshifted codepoint and text for a character key.
func CharacterMeta(k ebiten.Key, mods int) (rune, string) {
	shift := mods&ModShift != 0
	if k >= ebiten.KeyA && k <= ebiten.KeyZ {
		base := rune('a' + (k - ebiten.KeyA))
		if shift {
			return base, string(base - 32)
		}
		return base, string(base)
	}
	if k >= ebiten.Key0 && k <= ebiten.Key9 {
		base := rune('0' + (k - ebiten.Key0))
		return base, string(base)
	}
	if k == ebiten.KeySpace {
		return ' ', " "
	}
	return 0, ""
}

func CurrentMods() int {
	mods := 0
	if ebiten.IsKeyPressed(ebiten.KeyShiftLeft) || ebiten.IsKeyPressed(ebiten.KeyShiftRight) {
		mods |= ModShift
	}
	if ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyControlLeft) || ebiten.IsKeyPressed(ebiten.KeyControlRight) {
		mods |= ModCtrl
	}
	if ebiten.IsKeyPressed(ebiten.KeyAlt) || ebiten.IsKeyPressed(ebiten.KeyAltLeft) || ebiten.IsKeyPressed(ebiten.KeyAltRight) {
		mods |= ModAlt
	}
	if ebiten.IsKeyPressed(ebiten.KeyMeta) || ebiten.IsKeyPressed(ebiten.KeyMetaLeft) || ebiten.IsKeyPressed(ebiten.KeyMetaRight) {
		mods |= ModSuper
	}
	return mods
}

package kb

import (
	"fmt"
	"strconv"
)

// Key is one physical key. ID is the position code used for lighting, Logic
// the code used for key values, Scan the Windows scan code (0xE0xx when
// extended), Code the browser's KeyboardEvent.code. X, Y and W are in the
// layout's own units, where a regular key is 50 wide.
type Key struct {
	ID    int    `json:"id"`
	Logic int    `json:"-"`
	Name  string `json:"name"`
	Cap   string `json:"cap"`
	Sub   string `json:"sub"`
	Code  string `json:"code"`
	Hex   string `json:"hex"`
	Scan  uint16 `json:"-"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	W     int    `json:"w"`
}

// FnID is the Fn key. The firmware does not let it be changed.
const FnID = 62

var Keys = []Key{
	{0, 47, "Esc", "Esc", "` ~", "Escape", "02002900", 0x01, 0, 0, 54},
	{1, 36, "1", "1", "F1", "Digit1", "02001e00", 0x02, 58, 0, 54},
	{2, 37, "2", "2", "F2", "Digit2", "02001f00", 0x03, 116, 0, 54},
	{3, 38, "3", "3", "F3", "Digit3", "02002000", 0x04, 174, 0, 54},
	{4, 39, "4", "4", "F4", "Digit4", "02002100", 0x05, 232, 0, 54},
	{5, 40, "5", "5", "F5", "Digit5", "02002200", 0x06, 290, 0, 54},
	{6, 41, "6", "6", "F6", "Digit6", "02002300", 0x07, 348, 0, 54},
	{7, 42, "7", "7", "F7", "Digit7", "02002400", 0x08, 406, 0, 54},
	{8, 43, "8", "8", "F8", "Digit8", "02002500", 0x09, 464, 0, 54},
	{9, 44, "9", "9", "F9", "Digit9", "02002600", 0x0A, 522, 0, 54},
	{10, 45, "0", "0", "F10", "Digit0", "02002700", 0x0B, 580, 0, 54},
	{11, 51, "-", "-", "F11", "Minus", "02002d00", 0x0C, 638, 0, 54},
	{12, 52, "=", "=", "F12", "Equal", "02002e00", 0x0D, 696, 0, 54},
	{13, 48, "Backspace", "←", "", "Backspace", "02002a00", 0x0E, 754, 0, 112},

	{14, 49, "Tab", "Tab", "", "Tab", "02002b00", 0x0F, 0, 58, 83},
	{15, 26, "Q", "Q", "", "KeyQ", "02001400", 0x10, 87, 58, 54},
	{16, 32, "W", "W", "P1", "KeyW", "02001a00", 0x11, 145, 58, 54},
	{17, 14, "E", "E", "P2", "KeyE", "02000800", 0x12, 203, 58, 54},
	{18, 27, "R", "R", "P3", "KeyR", "02001500", 0x13, 261, 58, 54},
	{19, 29, "T", "T", "", "KeyT", "02001700", 0x14, 319, 58, 54},
	{20, 34, "Y", "Y", "", "KeyY", "02001c00", 0x15, 377, 58, 54},
	{21, 30, "U", "U", "PrtSc", "KeyU", "02001800", 0x16, 435, 58, 54},
	{22, 18, "I", "I", "ScrLk", "KeyI", "02000c00", 0x17, 493, 58, 54},
	{23, 24, "O", "O", "Pause", "KeyO", "02001200", 0x18, 551, 58, 54},
	{24, 25, "P", "P", "Luz −", "KeyP", "02001300", 0x19, 609, 58, 54},
	{25, 53, "[", "[", "Luz +", "BracketLeft", "02002f00", 0x1A, 667, 58, 54},
	{26, 54, "]", "]", "Efeito", "BracketRight", "02003000", 0x1B, 725, 58, 54},
	{27, 55, "\\", "\\", "", "Backslash", "02003100", 0x2B, 783, 58, 83},

	{28, 62, "Caps Lock", "Caps", "", "CapsLock", "02003900", 0x3A, 0, 116, 98},
	{29, 10, "A", "A", "Play", "KeyA", "02000400", 0x1E, 102, 116, 54},
	{30, 28, "S", "S", "Ant.", "KeyS", "02001600", 0x1F, 160, 116, 54},
	{31, 13, "D", "D", "Próx.", "KeyD", "02000700", 0x20, 218, 116, 54},
	{32, 15, "F", "F", "Mudo", "KeyF", "02000900", 0x21, 276, 116, 54},
	{33, 16, "G", "G", "Vol −", "KeyG", "02000a00", 0x22, 334, 116, 54},
	{34, 17, "H", "H", "Vol +", "KeyH", "02000b00", 0x23, 392, 116, 54},
	{35, 19, "J", "J", "Ins", "KeyJ", "02000d00", 0x24, 450, 116, 54},
	{36, 20, "K", "K", "Home", "KeyK", "02000e00", 0x25, 508, 116, 54},
	{37, 21, "L", "L", "PgUp", "KeyL", "02000f00", 0x26, 566, 116, 54},
	{38, 56, ";", ";", "", "Semicolon", "02003300", 0x27, 624, 116, 54},
	{39, 57, "'", "'", "", "Quote", "02003400", 0x28, 682, 116, 54},
	{40, 46, "Enter", "Enter", "", "Enter", "02002800", 0x1C, 740, 116, 126},

	{41, 3, "Shift esquerdo", "Shift", "", "ShiftLeft", "02000002", 0x2A, 0, 174, 112},
	{42, 35, "Z", "Z", "", "KeyZ", "02001d00", 0x2C, 116, 174, 54},
	{43, 33, "X", "X", "", "KeyX", "02001b00", 0x2D, 174, 174, 54},
	{44, 12, "C", "C", "", "KeyC", "02000600", 0x2E, 232, 174, 54},
	{45, 31, "V", "V", "", "KeyV", "02001900", 0x2F, 290, 174, 54},
	{46, 11, "B", "B", "", "KeyB", "02000500", 0x30, 348, 174, 54},
	{47, 23, "N", "N", "", "KeyN", "02001100", 0x31, 406, 174, 54},
	{48, 22, "M", "M", "Del", "KeyM", "02001000", 0x32, 464, 174, 54},
	{49, 59, ",", ",", "End", "Comma", "02003600", 0x33, 522, 174, 54},
	{50, 60, ".", ".", "PgDn", "Period", "02003700", 0x34, 580, 174, 54},
	{51, 61, "/", "/", "↑", "Slash", "02003800", 0x35, 638, 174, 54},
	{52, 7, "Shift direito", "Shift", "", "ShiftRight", "02000020", 0x36, 696, 174, 170},

	{53, 2, "Ctrl esquerdo", "Ctrl", "", "ControlLeft", "02000001", 0x1D, 0, 232, 69},
	{54, 5, "Windows", "Win", "", "MetaLeft", "02000008", 0xE05B, 73, 232, 69},
	{55, 4, "Alt esquerdo", "Alt", "", "AltLeft", "02000004", 0x38, 146, 232, 69},
	{57, 50, "Espaço", "", "", "Space", "02002c00", 0x39, 219, 232, 355},
	{59, 8, "Alt direito", "Alt", "←", "AltRight", "02000040", 0xE038, 578, 232, 69},
	{60, 1, "Menu", "Menu", "↓", "ContextMenu", "02006500", 0xE05D, 651, 232, 69},
	{61, 6, "Ctrl direito", "Ctrl", "→", "ControlRight", "02000010", 0xE01D, 724, 232, 69},
	{62, 0, "Fn", "Fn", "", "", "", 0, 797, 232, 69},
}

// KeyByID finds a key, or returns nil.
func KeyByID(id int) *Key {
	for i := range Keys {
		if Keys[i].ID == id {
			return &Keys[i]
		}
	}
	return nil
}

// Action is something a key can do, stored as the firmware's value in hex.
type Action struct {
	Hex   string `json:"hex"`
	Label string `json:"label"`
}

type Group struct {
	Name    string   `json:"name"`
	Actions []Action `json:"actions"`
}

var Groups = []Group{
	{"Sistema", []Action{
		{"02000000", "Desativada"}, {"0a020002", "Bloquear tecla Windows"},
		{"02004600", "Capturar tela"}, {"03000192", "Calculadora"}, {"03000194", "Meu computador"},
		{"0300018a", "E-mail"},
	}},
	{"Mouse", []Action{
		{"01010001", "Clique esquerdo"}, {"01010002", "Clique direito"}, {"01010004", "Clique do meio"},
		{"01010008", "Voltar"}, {"01010010", "Avançar"},
	}},
	{"Mídia", []Action{
		{"030000cd", "Tocar ou pausar"}, {"030000b5", "Próxima música"}, {"030000b6", "Música anterior"},
		{"030000b7", "Parar"}, {"030000e9", "Aumentar volume"}, {"030000ea", "Diminuir volume"},
		{"030000e2", "Mudo"}, {"03000183", "Abrir player"},
	}},
	{"Navegador", []Action{
		{"03000224", "Página anterior"}, {"03000225", "Próxima página"}, {"03000227", "Recarregar"},
		{"03000223", "Página inicial"}, {"03000221", "Pesquisar"}, {"0300022a", "Favoritos"},
	}},
	{"Teclado", []Action{
		{"0a060002", "Ligar ou desligar perfil 1"}, {"0a060003", "Ligar ou desligar perfil 2"},
		{"0a060004", "Ligar ou desligar perfil 3"}, {"09020001", "Aumentar brilho"},
		{"09020002", "Diminuir brilho"}, {"09030001", "Luz mais rápida"}, {"09030002", "Luz mais lenta"},
		{"09060002", "Ligar ou desligar a luz"},
	}},
	{"Teclas", []Action{
		{"02002900", "Esc"}, {"02003a00", "F1"}, {"02003b00", "F2"}, {"02003c00", "F3"}, {"02003d00", "F4"},
		{"02003e00", "F5"}, {"02003f00", "F6"}, {"02004000", "F7"}, {"02004100", "F8"}, {"02004200", "F9"},
		{"02004300", "F10"}, {"02004400", "F11"}, {"02004500", "F12"}, {"02006800", "F13"}, {"02006900", "F14"},
		{"02006a00", "F15"}, {"02006b00", "F16"}, {"02003500", "`"}, {"02004900", "Insert"}, {"02004c00", "Delete"},
		{"02004a00", "Home"}, {"02004d00", "End"}, {"02004b00", "Page Up"}, {"02004e00", "Page Down"},
		{"02005200", "Seta para cima"}, {"02005100", "Seta para baixo"}, {"02005000", "Seta para a esquerda"},
		{"02004f00", "Seta para a direita"}, {"02004700", "Scroll Lock"}, {"02004800", "Pause"},
		{"02005300", "Num Lock"}, {"02006400", "Tecla ABNT \\ |"}, {"02008700", "Tecla ABNT / ?"},
	}},
}

// ParseAction reads a stored action. It only lets through regular keys (with
// any modifiers) and the values listed in Groups: others are not known to be
// safe, and some lock the keyboard until it is replugged.
func ParseAction(s string) (uint32, error) {
	bad := fmt.Errorf("função desconhecida: %q", s)
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil || len(s) != 8 {
		return 0, bad
	}
	if v>>16 == 0x0200 && (v>>8&0xFF) <= 0xA4 {
		return uint32(v), nil
	}
	for _, g := range Groups {
		for _, a := range g.Actions {
			if a.Hex == s {
				return uint32(v), nil
			}
		}
	}
	return 0, bad
}

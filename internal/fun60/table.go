package fun60

import (
	"fmt"

	"sk61/internal/kb"
)

// This package speaks the protocol of the MonsGeek FUN60 Pro (wired).
//
// The key IDs, names, caps, codes, hex values and scan codes match the SK61
// table, so profiles, colors and automations keep working. Only the logic
// position and a few layout details differ.

// matrixPos maps a key ID to its position in the FUN60 matrix.
//
// The matrix position is column*6 + row, and the FUN60 reports 126 positions.
var matrixPos = map[int]int{
	0: 1, 1: 7, 2: 13, 3: 19, 4: 25, 5: 31, 6: 37, 7: 43, 8: 49, 9: 55,
	10: 61, 11: 67, 12: 73, 13: 79,
	14: 2, 15: 8, 16: 14, 17: 20, 18: 26, 19: 32, 20: 38, 21: 44, 22: 50,
	23: 56, 24: 62, 25: 68, 26: 74, 27: 80,
	28: 3, 29: 9, 30: 15, 31: 21, 32: 27, 33: 33, 34: 39, 35: 45, 36: 51,
	37: 57, 38: 63, 39: 69, 40: 81,
	41: 4, 42: 16, 43: 22, 44: 28, 45: 34, 46: 40, 47: 46, 48: 52, 49: 58,
	50: 64, 51: 70, 52: 76,
	53: 5, 54: 17, 55: 23, 57: 41, 59: 65, 60: 77, 61: 83, 62: 71,
}

// Keys is the FUN60 key table. It is the SK61 table with the FUN60 matrix
// positions, the F1 to F12 secondary legends and the FUN60 bottom row.
var Keys = buildKeys()

// subLabels are the secondary legends shown on the key caps, taken from the
// factory Fn layer.
var subLabels = map[int]string{
	0: "`", 13: "Del", 54: "Win lock", 44: "Calc", 22: "Ins", 48: "Mudo",
	24: "PrtSc", 49: "Vol −", 50: "Vol +",
	25: "Luz", 26: "Luz", 38: "Luz", 39: "Luz", 27: "Luz", 40: "Luz", 51: "Luz",
}

func buildKeys() []kb.Key {
	out := make([]kb.Key, len(kb.Keys))
	for i, k := range kb.Keys {
		k.Logic = matrixPos[k.ID]
		if k.ID >= 1 && k.ID <= 12 {
			k.Sub = fmt.Sprintf("F%d", k.ID)
		} else {
			k.Sub = subLabels[k.ID]
		}
		// The FUN60 bottom row is Alt right, Fn, Menu and Ctrl right.
		switch k.ID {
		case 59: // Alt right
			k.X, k.Y, k.W = 578, 232, 69
		case 62: // Fn
			k.X, k.Y, k.W = 651, 232, 69
		case 60: // Menu
			k.X, k.Y, k.W = 724, 232, 69
		case 61: // Ctrl right
			k.X, k.Y, k.W = 797, 232, 69
		}
		out[i] = k
	}
	return out
}

// KeyByID finds a key, or returns nil.
func KeyByID(id int) *kb.Key {
	for i := range Keys {
		if Keys[i].ID == id {
			return &Keys[i]
		}
	}
	return nil
}

// Groups lists the actions the FUN60 accepts. It is the SK61 list without the
// "Teclado" group, without "Bloquear tecla Windows" and without the browser
// items the FUN60 firmware does not know.
var Groups = []kb.Group{
	{Name: "Sistema", Actions: []kb.Action{
		{Hex: "02000000", Label: "Desativada"}, {Hex: "02004600", Label: "Capturar tela"},
		{Hex: "03000192", Label: "Calculadora"}, {Hex: "03000194", Label: "Meu computador"}, {Hex: "0300018a", Label: "E-mail"},
	}},
	{Name: "Mouse", Actions: []kb.Action{
		{Hex: "01010001", Label: "Clique esquerdo"}, {Hex: "01010002", Label: "Clique direito"}, {Hex: "01010004", Label: "Clique do meio"},
		{Hex: "01010008", Label: "Voltar"}, {Hex: "01010010", Label: "Avançar"},
	}},
	{Name: "Mídia", Actions: []kb.Action{
		{Hex: "030000cd", Label: "Tocar ou pausar"}, {Hex: "030000b5", Label: "Próxima música"}, {Hex: "030000b6", Label: "Música anterior"},
		{Hex: "030000b7", Label: "Parar"}, {Hex: "030000e9", Label: "Aumentar volume"}, {Hex: "030000ea", Label: "Diminuir volume"},
		{Hex: "030000e2", Label: "Mudo"}, {Hex: "03000183", Label: "Abrir player"},
	}},
	{Name: "Navegador", Actions: []kb.Action{
		{Hex: "03000221", Label: "Pesquisar"}, {Hex: "03000223", Label: "Página inicial"},
	}},
	{Name: "Teclas", Actions: []kb.Action{
		{Hex: "02002900", Label: "Esc"}, {Hex: "02003a00", Label: "F1"}, {Hex: "02003b00", Label: "F2"}, {Hex: "02003c00", Label: "F3"}, {Hex: "02003d00", Label: "F4"},
		{Hex: "02003e00", Label: "F5"}, {Hex: "02003f00", Label: "F6"}, {Hex: "02004000", Label: "F7"}, {Hex: "02004100", Label: "F8"}, {Hex: "02004200", Label: "F9"},
		{Hex: "02004300", Label: "F10"}, {Hex: "02004400", Label: "F11"}, {Hex: "02004500", Label: "F12"}, {Hex: "02006800", Label: "F13"}, {Hex: "02006900", Label: "F14"},
		{Hex: "02006a00", Label: "F15"}, {Hex: "02006b00", Label: "F16"}, {Hex: "02003500", Label: "`"}, {Hex: "02004900", Label: "Insert"}, {Hex: "02004c00", Label: "Delete"},
		{Hex: "02004a00", Label: "Home"}, {Hex: "02004d00", Label: "End"}, {Hex: "02004b00", Label: "Page Up"}, {Hex: "02004e00", Label: "Page Down"},
		{Hex: "02005200", Label: "Seta para cima"}, {Hex: "02005100", Label: "Seta para baixo"}, {Hex: "02005000", Label: "Seta para a esquerda"},
		{Hex: "02004f00", Label: "Seta para a direita"}, {Hex: "02004700", Label: "Scroll Lock"}, {Hex: "02004800", Label: "Pause"},
		{Hex: "02005300", Label: "Num Lock"}, {Hex: "02006400", Label: "Tecla ABNT \\ |"}, {Hex: "02008700", Label: "Tecla ABNT / ?"},
	}},
}

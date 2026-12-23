//go:build server

package whatsapp

import (
	"encoding/json"
	"testing"
)

func TestContentVariablesJSON_Broadcast(t *testing.T) {
	cases := map[string]struct{ message, want string }{
		"texto simple":       {"Promo 2x1", "Promo 2x1"},
		"saltos de línea":    {"Aviso:\n\nCerramos el 25.\r\nAbrimos el 26.", "Aviso: Cerramos el 25. Abrimos el 26."},
		"tabs y espacios":    {"Lunes\t7am      a 9pm", "Lunes 7am a 9pm"},
		"comillas y barras":  {`Clase "HIIT" 50\50 <hoy> & mañana`, `Clase "HIIT" 50\50 <hoy> & mañana`},
		"emoji":              {"Feliz Navidad 🎄💪❤️", "Feliz Navidad 🎄💪❤️"},
		"emoji muy reciente": {"Cansado \U0001FAE9", "Cansado \U0001FAE9"},
		"emoji de bandera":   {"🏴\U000E0067\U000E0062\U000E007F", "🏴\U000E0067\U000E0062\U000E007F"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			raw := contentVariablesJSON("broadcast_freeform", map[string]string{
				"member_first_name": "Ana",
				"gym_name":          "Gym Fuerte",
				"message":           tc.message,
			})
			var got map[string]string
			if err := json.Unmarshal([]byte(raw), &got); err != nil {
				t.Fatalf("JSON inválido %s: %v", raw, err)
			}
			if len(got) != 3 || got["1"] != "Ana" || got["2"] != "Gym Fuerte" || got["3"] != tc.want {
				t.Fatalf("variables = %q, message esperado %q", got, tc.want)
			}
		})
	}
}

func TestContentVariablesJSON_TemplateDesconocido(t *testing.T) {
	if got := contentVariablesJSON("no_existe", map[string]string{"a": "b"}); got != "" {
		t.Fatalf("got %q, want vacío", got)
	}
}

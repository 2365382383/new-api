package model

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestShopBuyerDataRequiresCompleteSessionJSON(t *testing.T) {
	valid := " \n{\"accessToken\":\"synthetic-token\",\"user\":{\"email\":\"buyer@example.test\"},\"extra\":{\"preserve\":true}}\n "
	for _, tc := range []struct {
		name    string
		session string
		valid   bool
	}{
		{"complete access token session preserves original text", valid, true},
		{"session token is also accepted", `{"sessionToken":"synthetic","user":{"email":"buyer@example.test"}}`, true},
		{"empty", "  ", false},
		{"invalid JSON", "{broken", false},
		{"bare token", "synthetic-token", false},
		{"array", `[]`, false},
		{"missing token", `{"user":{"email":"buyer@example.test"}}`, false},
		{"empty token", `{"accessToken":"  ","user":{"email":"buyer@example.test"}}`, false},
		{"Unicode whitespace token", `{"accessToken":"\u0085\ufeff","user":{"email":"buyer@example.test"}}`, false},
		{"missing profile", `{"accessToken":"synthetic"}`, false},
		{"non-string email", `{"accessToken":"synthetic","user":{"email":123}}`, false},
		{"empty email", `{"accessToken":"synthetic","user":{"email":" "}}`, false},
		{"too long even with trailing whitespace", valid + strings.Repeat(" ", shopSessionMaxLength), false},
		{"too long in UTF-16 code units", `{"accessToken":"synthetic","user":{"email":"buyer@example.test"},"extra":"` + strings.Repeat("😀", 50_000) + `"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := shopBuyerData(ShopProductOpenAI, map[string]string{"session": tc.session})
			if !tc.valid {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			var stored map[string]string
			require.NoError(t, json.Unmarshal([]byte(data), &stored))
			require.Equal(t, tc.session, stored["session"])
		})
	}
}

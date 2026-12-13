package webhook

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestVerify(t *testing.T) {
	body := []byte(`{"entry":[]}`)
	tests := []struct {
		name     string
		verify   func(body []byte, header, secret string) bool
		header   string
		secret   string
		expected bool
	}{
		{name: "meta: right signature", verify: VerifyMeta, header: SignMeta(body, "app-secret"), secret: "app-secret", expected: true},
		{name: "meta: wrong secret", verify: VerifyMeta, header: SignMeta(body, "other"), secret: "app-secret"},
		{name: "meta: missing prefix", verify: VerifyMeta, header: SignTermii(body, "app-secret")[:64], secret: "app-secret"},
		{name: "meta: no secret set refuses everything", verify: VerifyMeta, header: SignMeta(body, ""), secret: ""},
		{name: "termii: right signature", verify: VerifyTermii, header: SignTermii(body, "sms-secret"), secret: "sms-secret", expected: true},
		{name: "termii: not hex", verify: VerifyTermii, header: "zz", secret: "sms-secret"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.verify(body, tt.header, tt.secret))
		})
	}

	t.Run("a changed body fails", func(t *testing.T) {
		assert.False(t, VerifyMeta([]byte(`{"entry":[{}]}`), SignMeta(body, "app-secret"), "app-secret"))
	})
}

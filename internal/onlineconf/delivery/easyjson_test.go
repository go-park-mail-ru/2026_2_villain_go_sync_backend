package delivery

import (
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/jsoncodec"
	"strings"
	"testing"
)

func TestEasyJSONOptionalFields(t *testing.T) {
	for _, tc := range []struct {
		body              string
		present, hasValue bool
	}{
		{`{}`, false, false},
		{`{"enabled":null}`, true, false},
		{`{"enabled":false}`, true, true},
	} {
		var input flagInput
		if err := jsoncodec.Decode(strings.NewReader(tc.body), &input); err != nil {
			t.Fatal(err)
		}
		if input.Enabled.Present != tc.present || (input.Enabled.Value != nil) != tc.hasValue {
			t.Fatalf("wrong presence for %s: %+v", tc.body, input.Enabled)
		}
	}
	var input flagInput
	if err := jsoncodec.Decode(strings.NewReader(`{"actor_user_id":1}`), &input); err == nil {
		t.Fatal("accepted unknown field")
	}
}

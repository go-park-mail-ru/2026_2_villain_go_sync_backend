package jsoncodec_test

import (
	"encoding/json"
	"io"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/resume"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/jsoncodec"
)

func TestDecodeResumePresenceAndSanitization(t *testing.T) {
	for _, tc := range []struct {
		body      string
		salary    string
		skillsNil bool
	}{
		{`{"title":"<b>CV</b>"}`, "", true},
		{`{"title":"<b>CV</b>","salary_from":null,"skills":[]}`, "null", false},
		{`{"title":"<b>CV</b>","salary_from":0}`, "0", true},
	} {
		var dst resume.UpsertRequest
		if err := jsoncodec.Decode(strings.NewReader(tc.body), &dst); err != nil {
			t.Fatal(err)
		}
		if string(dst.SalaryFrom) != tc.salary || (dst.Skills == nil) != tc.skillsNil || dst.Title.String() != "CV" {
			t.Fatalf("unexpected result: %+v", dst)
		}
	}
}

func TestDecodeRejectsInvalidDocuments(t *testing.T) {
	for _, body := range []string{"", `null`, `{} {}`, `{"title":1}`, `{"title":"CV","unknown":[1,]}`} {
		var dst resume.UpsertRequest
		if err := jsoncodec.Decode(strings.NewReader(body), &dst); err == nil {
			t.Fatalf("accepted %s", body)
		}
	}
}

func TestMarshalContainersMatchesJSON(t *testing.T) {
	value := struct {
		Data any `json:"data,omitempty"`
	}{pagination.Response[resume.ResumeResponse]{Items: []resume.ResumeResponse{}, Pagination: pagination.Metadata{Limit: 12}}}
	actual, err := jsoncodec.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	if err := json.Unmarshal(actual, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(expected, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %s, want %s", actual, expected)
	}
	for _, value := range []any{make(chan int), math.Inf(1), json.RawMessage(`{"broken":`)} {
		if _, err := jsoncodec.Marshal(value); err == nil {
			t.Fatalf("accepted %T", value)
		}
	}
}

type failedReader struct{}

func (failedReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }
func TestDecodePreservesReadError(t *testing.T) {
	var dst resume.UpsertRequest
	if err := jsoncodec.Decode(failedReader{}, &dst); err != io.ErrUnexpectedEOF {
		t.Fatalf("error = %v", err)
	}
}

func TestMarshalRejectsCycle(t *testing.T) {
	value := map[string]any{}
	value["self"] = value
	if _, err := jsoncodec.Marshal(value); err == nil {
		t.Fatal("accepted cyclic map")
	}
}

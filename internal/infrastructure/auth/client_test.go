package auth

import (
	"github.com/labstack/echo/v4"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIDs(t *testing.T) {
	raw := []byte(`{"Project":"p","Users":[{"UID":"a","ID":"old"}]}`)
	ids, err := parseIDs(raw, "p")
	if err != nil || ids["a"] != "old" {
		t.Fatal(err)
	}
	if _, err = parseIDs(raw, "wrong"); err == nil {
		t.Fatal("wrong project")
	}
	for _, pair := range []string{`{"UID":"a","ID":"2"}`, `{"UID":"b","ID":"old"}`, `{"UID":"b","ID":"fb:1"}`, `{}`} {
		if _, err = parseIDs([]byte(strings.Replace(string(raw), "]", ","+pair+"]", 1)), "p"); err == nil {
			t.Fatal(pair)
		}
	}
}
func TestPage(t *testing.T) {
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest("GET", "/auth/login", nil), rec)
	client := Client{project: "example"}
	if err := client.Page(c, false); err != nil || !strings.Contains(rec.Body.String(), `projectId:"example"`) {
		t.Fatal(err)
	}
	if _, _, err := client.Verify(c); err == nil {
		t.Fatal("missing login headers")
	}
}

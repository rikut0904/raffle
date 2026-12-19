package auth

import (
	"context"
	"errors"
	"firebase.google.com/go/v4/auth"
	"github.com/labstack/echo/v4"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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

type fakeIdentity struct {
	token   auth.Token
	profile auth.UserRecord
	revoked bool
}

func (f fakeIdentity) VerifyIDTokenAndCheckRevoked(_ context.Context, raw string) (*auth.Token, error) {
	if f.revoked || raw != "test" {
		return nil, errors.New("invalid token")
	}
	return &f.token, nil
}
func (f fakeIdentity) GetUser(context.Context, string) (*auth.UserRecord, error) {
	return &f.profile, nil
}

func TestFirebaseLogin(t *testing.T) {
	for _, name := range []string{"existing", "new", "disabled", "unverified", "revoked", "stale", "mismatch", "cross-origin", "missing-bearer"} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest("POST", "/auth/callback", nil)
			req.Header.Set("Sec-Fetch-Site", "same-origin")
			req.Header.Set("X-Login", "firebase")
			req.Header.Set("Authorization", "Bearer test")
			f := fakeIdentity{token: auth.Token{UID: "uid", AuthTime: time.Now().Unix()}, profile: auth.UserRecord{UserInfo: &auth.UserInfo{UID: "uid", Email: "test@example.org"}, EmailVerified: true}}
			want := ""
			switch name {
			case "existing":
				want = "original"
			case "new":
				f.token.UID = "new"
				f.profile.UID = "new"
				want = "fb:new"
			case "disabled":
				f.profile.Disabled = true
			case "unverified":
				f.profile.EmailVerified = false
			case "revoked":
				f.revoked = true
			case "stale":
				f.token.AuthTime -= 600
			case "mismatch":
				f.profile.UID = "other"
			case "cross-origin":
				req.Header.Set("Sec-Fetch-Site", "cross-site")
			case "missing-bearer":
				req.Header.Set("Authorization", "test")
			}
			client := Client{auth: f, ids: map[string]string{"uid": "original"}}
			got, _, err := client.Verify(echo.New().NewContext(req, httptest.NewRecorder()))
			if got != want || (err == nil) != (want != "") {
				t.Fatalf("id=%q err=%v", got, err)
			}
		})
	}
}

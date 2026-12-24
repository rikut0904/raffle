package auth

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"os"
	"strings"
	"time"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/auth"
	"github.com/labstack/echo/v4"
	"google.golang.org/api/option"
)

type identitySource interface {
	VerifyIDTokenAndCheckRevoked(context.Context, string) (*auth.Token, error)
	GetUser(context.Context, string) (*auth.UserRecord, error)
}

type Client struct {
	auth                 identitySource
	project, key, domain string
	ids                  map[string]string
}

type Mapping struct {
	Project string
	Users   []struct{ UID, ID string }
}

func parseIDs(raw []byte, project string) (map[string]string, error) {
	var m Mapping
	if json.Unmarshal(raw, &m) != nil || m.Project != project || len(m.Users) == 0 {
		return nil, errors.New("missing or incorrect Firebase identity map")
	}
	ids := map[string]string{}
	seen := map[string]bool{}
	for _, u := range m.Users {
		if strings.TrimSpace(u.UID) == "" || strings.TrimSpace(u.ID) == "" || strings.HasPrefix(u.ID, "fb:") || ids[u.UID] != "" || seen[u.ID] {
			return nil, errors.New("invalid or duplicate identity")
		}
		ids[u.UID] = u.ID
		seen[u.ID] = true
	}
	return ids, nil
}

func New() (*Client, error) {
	p, k, d := os.Getenv("FIREBASE_PROJECT_ID"), os.Getenv("FIREBASE_WEB_API_KEY"), os.Getenv("FIREBASE_AUTH_DOMAIN")
	if p == "" || k == "" || d == "" {
		return nil, errors.New("Firebase configuration missing")
	}
	raw, err := os.ReadFile(os.Getenv("FIREBASE_ID_MAP_FILE"))
	if err != nil {
		return nil, err
	}
	ids, err := parseIDs(raw, p)
	if err != nil {
		return nil, err
	}
	var opts []option.ClientOption
	if sa := os.Getenv("FIREBASE_SERVICE_ACCOUNT_JSON"); sa != "" {
		opts = append(opts, option.WithCredentialsJSON([]byte(sa)))
	}
	ctx := context.Background()
	app, err := firebase.NewApp(ctx, &firebase.Config{ProjectID: p}, opts...)
	if err != nil {
		return nil, err
	}
	a, err := app.Auth(ctx)
	if err != nil {
		return nil, err
	}
	return &Client{a, p, k, d, ids}, nil
}

func (f *Client) Verify(c echo.Context) (string, *auth.UserRecord, error) {
	// Cross-origin forms cannot supply this header. Require a same-origin fetch as well.
	r := c.Request()
	denied := echo.NewHTTPError(http.StatusUnauthorized, "ログインをやり直してください")
	if r.Header.Get("Sec-Fetch-Site") != "same-origin" || r.Header.Get("X-Login") != "firebase" {
		return "", nil, denied
	}
	ctx := r.Context()
	raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || raw == "" {
		return "", nil, denied
	}
	token, err := f.auth.VerifyIDTokenAndCheckRevoked(ctx, raw)
	if err != nil || token == nil || token.UID == "" || token.AuthTime < time.Now().Unix()-300 {
		return "", nil, denied
	}
	u, err := f.auth.GetUser(ctx, token.UID)
	if err != nil || u == nil || u.UserInfo == nil || u.UID != token.UID || u.Disabled || u.Email == "" || !u.EmailVerified {
		return "", nil, denied
	}
	id := f.ids[u.UID]
	if id == "" {
		id = "fb:" + u.UID
	}
	return id, u, nil
}

// Keep Firebase credentials in memory only. Each application issues its own HttpOnly cookie.
func (f *Client) Page(c echo.Context, signup bool) error {
	h := c.Response().Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Frame-Options", "DENY")
	return page.Execute(c.Response(), map[string]any{"Key": f.key, "Project": f.project, "Domain": f.domain, "Signup": signup})
}

var page = template.Must(template.New("login").Parse(`<!doctype html><html lang="ja"><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>アカウント認証</title><style>body{font:16px system-ui;color:#142e38;background:#f4f7fa}main{max-width:360px;margin:10vh auto;padding:2rem;background:white;border-radius:16px}input,button{display:block;width:100%;box-sizing:border-box;padding:12px;margin:8px 0 20px;border:1px solid #abc;border-radius:8px;font:inherit}button{background:#164d51;color:white;cursor:pointer}a{color:#164d51}</style>
<main><h1>{{if .Signup}}新規登録{{else}}ログイン{{end}}</h1>
<form id="login" method="post"><label>メールアドレス<input type="email" id="email" required autocomplete="email"></label>
<label>パスワード<input type="password" id="pw" required autocomplete="{{if .Signup}}new-password{{else}}current-password{{end}}"></label>
<button>続ける</button></form><button id="google">Google で続ける</button><button id="reset">パスワードを再設定</button>
<a href="{{if .Signup}}/auth/login{{else}}/auth/signup{{end}}">{{if .Signup}}ログインへ{{else}}新規登録へ{{end}}</a>
<p role="status" id="msg"></p></main>
<script type="module">
import {initializeApp} from "https://www.gstatic.com/firebasejs/11.10.0/firebase-app.js";
import {initializeAuth,inMemoryPersistence,browserPopupRedirectResolver,GoogleAuthProvider,signInWithPopup,signInWithEmailAndPassword,createUserWithEmailAndPassword,sendEmailVerification,sendPasswordResetEmail} from "https://www.gstatic.com/firebasejs/11.10.0/firebase-auth.js";
const auth=initializeAuth(initializeApp({apiKey:{{.Key}},projectId:{{.Project}},authDomain:{{.Domain}}}),{persistence:inMemoryPersistence,popupRedirectResolver:browserPopupRedirectResolver});
const el=id=>document.getElementById(id),message=s=>el("msg").textContent=s;
async function finish(p){
try{
 const {user}=await p;
 if(!user.emailVerified){await sendEmailVerification(user);message("確認メールを送信しました。確認後、再度ログインしてください。");return}
 const res=await fetch("/auth/callback"+location.search,{method:"POST",headers:{"X-Login":"firebase",Authorization:"Bearer "+await user.getIdToken()},redirect:"error"});
 if(!res.ok)throw Error();
 location.replace((await res.json()).next)
}catch{message("認証できませんでした。入力内容とメールの確認状態をご確認ください。")}
}
el("login").onsubmit=e=>{e.preventDefault();finish(({{.Signup}}?createUserWithEmailAndPassword:signInWithEmailAndPassword)(auth,el("email").value,el("pw").value))};
el("google").onclick=()=>finish(signInWithPopup(auth,new GoogleAuthProvider()));
el("reset").onclick=async()=>{if(!el("email").reportValidity())return;try{await sendPasswordResetEmail(auth,el("email").value)}catch{}message("登録済みの場合は再設定メールが届きます。")};
</script></html>`))

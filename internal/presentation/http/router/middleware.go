package router

import (
	"log"
	"net/http"
	"strings"

	"github.com/gorilla/sessions"
	"github.com/labstack/echo-contrib/session"
	"github.com/labstack/echo/v4"
)

func sessionOptions(maxAge int) *sessions.Options {
	return &sessions.Options{
		Path:     "/",
		HttpOnly: true,
		MaxAge:   maxAge,
		Secure:   false,
		SameSite: http.SameSiteLaxMode,
	}
}

func secureRequest(c echo.Context) bool {
	if c.IsTLS() {
		return true
	}
	forwardedProto := strings.TrimSpace(strings.Split(c.Request().Header.Get("X-Forwarded-Proto"), ",")[0])
	return strings.EqualFold(forwardedProto, "https")
}

func getSessionUserUID(c echo.Context) (string, error) {
	sess, err := session.Get("raffle_firebase", c)
	if err != nil {
		log.Printf("Session error: %v", err)
		return "", err
	}

	userUID, ok := sess.Values["uid"].(string)
	if !ok || userUID == "" {
		log.Printf("No uid in session; stored_keys=%d", len(sess.Values))
		delete(sess.Values, "uid")
		sess.Options = sessionOptions(-1)
		sess.Options.Secure = secureRequest(c)
		_ = sess.Save(c.Request(), c.Response())
		return "", echo.NewHTTPError(http.StatusUnauthorized, "ログインしてください")
	}

	return userUID, nil
}

func AuthMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			userUID, err := getSessionUserUID(c)
			if err != nil {
				return err
			}

			c.Set("userUID", userUID)
			return next(c)
		}
	}
}

func PageAuthMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			userUID, err := getSessionUserUID(c)
			if err != nil {

				return c.Redirect(http.StatusFound, "/login")
			}

			c.Set("userUID", userUID)
			return next(c)
		}
	}
}

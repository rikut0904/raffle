package handler

import (
	"fmt"
	"log"
	"net/http"

	"presentation-raffle/internal/domain/entity"
	"presentation-raffle/internal/infrastructure/auth"
	"presentation-raffle/internal/usecase"
	"strings"

	"github.com/gorilla/sessions"
	"github.com/labstack/echo-contrib/session"
	"github.com/labstack/echo/v4"
)

type AdminHandler struct {
	usecase      *usecase.AdminUsecase
	identity     *auth.Client
	errorMessage string
}

func secureRequest(c echo.Context) bool {
	if c.IsTLS() {
		return true
	}
	forwardedProto := strings.TrimSpace(strings.Split(c.Request().Header.Get("X-Forwarded-Proto"), ",")[0])
	return strings.EqualFold(forwardedProto, "https")
}

func NewAdminHandler(usecase *usecase.AdminUsecase, identity *auth.Client) *AdminHandler {
	return &AdminHandler{usecase: usecase, identity: identity}
}

func NewUnavailableAdminHandler(identity *auth.Client, message string) *AdminHandler {
	return &AdminHandler{identity: identity, errorMessage: message}
}

func (h *AdminHandler) BeginLogin(c echo.Context) error  { return h.beginAuth(c, "login") }
func (h *AdminHandler) BeginSignup(c echo.Context) error { return h.beginAuth(c, "signup") }
func (h *AdminHandler) beginAuth(c echo.Context, intent string) error {
	if h.errorMessage != "" {
		return echo.NewHTTPError(http.StatusServiceUnavailable, h.errorMessage)
	}
	return h.identity.Page(c, intent == "signup")
}
func (h *AdminHandler) Callback(c echo.Context) error {
	if h.errorMessage != "" {
		return echo.NewHTTPError(503)
	}
	id, u, err := h.identity.Verify(c)
	if err != nil {
		return err
	}
	sess, _ := session.Get("raffle_firebase", c)
	if sess == nil {
		return echo.NewHTTPError(500)
	}
	sess.Values = map[any]any{}
	user := entity.AuthenticatedUser{UID: id, Email: u.Email, EmailVerified: u.EmailVerified, DisplayName: u.DisplayName, PhotoURL: u.PhotoURL, Provider: "firebase"}
	saved, err := h.usecase.SyncUser(c.Request().Context(), user)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "ユーザー情報を保存できません")
	}

	sess.Options.Path = "/"
	sess.Options.MaxAge = 86400
	sess.Options.HttpOnly = true
	sess.Options.Secure = secureRequest(c)
	sess.Options.SameSite = http.SameSiteLaxMode
	sess.Values["uid"] = saved.UID
	if err := sess.Save(c.Request(), c.Response()); err != nil {
		log.Printf("Failed to save session: %v", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to save session")
	}

	return c.JSON(200, map[string]string{"next": "/dashboard"})
}

func (h *AdminHandler) clearSession(c echo.Context) {
	sess, err := session.Get("raffle_firebase", c)
	if err != nil {
		return
	}
	sess.Values = map[any]any{}
	sess.Options = &sessions.Options{Path: "/", MaxAge: -1, HttpOnly: true, Secure: secureRequest(c), SameSite: http.SameSiteLaxMode}
	_ = sess.Save(c.Request(), c.Response())
}

func (h *AdminHandler) Logout(c echo.Context) error {
	h.clearSession(c)
	return c.Redirect(302, "/login")
}
func (h *AdminHandler) GetMe(c echo.Context) error {
	if h.errorMessage != "" {
		return echo.NewHTTPError(http.StatusServiceUnavailable, h.errorMessage)
	}

	userUID := c.Get("userUID").(string)
	user, err := h.usecase.GetUser(c.Request().Context(), userUID)
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "User not found")
	}
	return c.JSON(http.StatusOK, user)
}

func (h *AdminHandler) ListRaffles(c echo.Context) error {
	if h.errorMessage != "" {
		return echo.NewHTTPError(http.StatusServiceUnavailable, h.errorMessage)
	}

	userUID := c.Get("userUID").(string)
	raffles, err := h.usecase.ListRaffles(c.Request().Context(), userUID)
	if err != nil {
		log.Printf("ListRaffles error for uid %s: %v", userUID, err)
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	return c.JSON(http.StatusOK, raffles)
}

func (h *AdminHandler) SaveRaffle(c echo.Context) error {
	if h.errorMessage != "" {
		return echo.NewHTTPError(http.StatusServiceUnavailable, h.errorMessage)
	}

	userUID := c.Get("userUID").(string)
	var k entity.Raffle
	if err := c.Bind(&k); err != nil {
		fmt.Printf("Bind error: %v\n", err)
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid request")
	}
	k.UserUID = userUID
	saved, err := h.usecase.SaveRaffle(c.Request().Context(), k)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	return c.JSON(http.StatusOK, saved)
}

func (h *AdminHandler) DeleteRaffle(c echo.Context) error {
	if h.errorMessage != "" {
		return echo.NewHTTPError(http.StatusServiceUnavailable, h.errorMessage)
	}

	userUID := c.Get("userUID").(string)
	id := c.Param("id")
	err := h.usecase.DeleteRaffle(c.Request().Context(), id, userUID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	return c.NoContent(http.StatusOK)
}

func (h *AdminHandler) GetRaffle(c echo.Context) error {
	if h.errorMessage != "" {
		return echo.NewHTTPError(http.StatusServiceUnavailable, h.errorMessage)
	}

	userUID := c.Get("userUID").(string)
	id := c.Param("id")
	raffle, err := h.usecase.GetRaffle(c.Request().Context(), userUID, id)
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "Raffle not found")
	}
	return c.JSON(http.StatusOK, raffle)
}

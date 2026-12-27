package authentication

import (
	"context"
	"net/http"
	"strings"
	"time"

	"notax/api/internal/core/apperr"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/infrastructure/photo"
)

const cookieName = "__Host-notax_session"

type principalKey struct{}

func PrincipalFrom(ctx context.Context) Principal {
	p, _ := ctx.Value(principalKey{}).(Principal)
	return p
}

// tokenFrom prefere o cabeçalho Authorization, usado pelo aplicativo mobile.
func tokenFrom(r *http.Request) (token string, cookie bool) {
	if h := r.Header.Get("Authorization"); h != "" {
		t, _ := strings.CutPrefix(h, "Bearer ")
		return t, false
	}
	if c, err := r.Cookie(cookieName); err == nil {
		return c.Value, true
	}
	return "", false
}

// Require exige uma sessão válida.
func (s *Service) Require(h httpx.HandlerFunc) http.HandlerFunc {
	return httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		token, _ := tokenFrom(r)
		if token == "" {
			return apperr.Unauthenticated()
		}
		p, err := s.Authenticate(r.Context(), token)
		if err != nil {
			return err
		}
		return h(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
	})
}

// current devolve a sessão de quem chama uma rota pública, ou uma identidade vazia.
func (s *Service) current(r *http.Request) Principal {
	token, _ := tokenFrom(r)
	if token == "" {
		return Principal{}
	}
	p, err := s.Authenticate(r.Context(), token)
	if err != nil {
		return Principal{}
	}
	return p
}

type authResponse struct {
	User      User      `json:"user"`
	Token     string    `json:"token,omitempty"` // somente mobile
	ExpiresAt time.Time `json:"expiresAt"`
}

// Respond entrega a sessão: cookie na web, token no corpo no aplicativo.
func Respond(w http.ResponseWriter, status int, out Issued, web bool) error {
	res := authResponse{User: out.User, ExpiresAt: out.ExpiresAt}
	if web {
		setCookie(w, out.Token, out.ExpiresAt)
	} else {
		res.Token = out.Token
	}
	return httpx.WriteJSON(w, status, res)
}

func setCookie(w http.ResponseWriter, value string, expires time.Time) {
	c := &http.Cookie{Name: cookieName, Value: value, Path: "/", Expires: expires,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode}
	if value == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

type tokenInput struct {
	Token string `json:"token"`
}

func (s *Service) Routes(handle func(pattern string, h http.HandlerFunc)) {
	handle("GET /setup", httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		access, err := s.Access(r.Context())
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, access)
	}))
	handle("POST /setup", httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		var in SetupInput
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		out, err := s.Setup(r.Context(), in)
		if err != nil {
			return err
		}
		return Respond(w, http.StatusCreated, out, in.ClientType != ClientMobile)
	}))
	handle("POST /auth/register", httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		var in RegisterInput
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		out, err := s.Register(r.Context(), in)
		if err != nil {
			return err
		}
		return Respond(w, http.StatusCreated, out, in.ClientType != ClientMobile)
	}))
	handle("POST /auth/login", httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		var in LoginInput
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		out, err := s.Login(r.Context(), in)
		if err != nil {
			return err
		}
		return Respond(w, http.StatusOK, out, in.ClientType != ClientMobile)
	}))
	handle("POST /auth/refresh", s.Require(func(w http.ResponseWriter, r *http.Request) error {
		token, cookie := tokenFrom(r)
		out, err := s.Refresh(r.Context(), PrincipalFrom(r.Context()), token)
		if err != nil {
			return err
		}
		return Respond(w, http.StatusOK, out, cookie)
	}))
	handle("POST /auth/logout", s.Require(func(w http.ResponseWriter, r *http.Request) error {
		if err := s.Logout(r.Context(), PrincipalFrom(r.Context())); err != nil {
			return err
		}
		setCookie(w, "", time.Unix(1, 0))
		return httpx.NoContent(w)
	}))
	handle("GET /auth/me", s.Require(func(w http.ResponseWriter, r *http.Request) error {
		return httpx.WriteJSON(w, http.StatusOK, PrincipalFrom(r.Context()).User)
	}))
	handle("PATCH /auth/me", s.Require(func(w http.ResponseWriter, r *http.Request) error {
		var in struct {
			Name string `json:"name"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		user, err := s.UpdateName(r.Context(), PrincipalFrom(r.Context()), in.Name)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, user)
	}))
	handle("POST /auth/me/password", s.Require(func(w http.ResponseWriter, r *http.Request) error {
		var in struct {
			CurrentPassword string `json:"currentPassword"`
			Password        string `json:"password"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		if err := s.ChangePassword(r.Context(), PrincipalFrom(r.Context()), in.CurrentPassword, in.Password); err != nil {
			return err
		}
		return httpx.NoContent(w)
	}))
	handle("POST /auth/me/email", s.Require(func(w http.ResponseWriter, r *http.Request) error {
		var in struct {
			emailPayload
			Password string `json:"password"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		if err := s.RequestEmailChange(r.Context(), PrincipalFrom(r.Context()), in.Email, in.Password); err != nil {
			return err
		}
		w.WriteHeader(http.StatusAccepted)
		return nil
	}))
	handle("POST /auth/email-change/confirm", httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		var in tokenInput
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		if err := s.ConfirmEmailChange(r.Context(), s.current(r), in.Token); err != nil {
			return err
		}
		return httpx.NoContent(w)
	}))
	handle("GET /auth/me/avatar", s.Require(func(w http.ResponseWriter, r *http.Request) error {
		content, err := s.Avatar(r.Context(), PrincipalFrom(r.Context()))
		if err != nil {
			return err
		}
		return photo.Write(w, content)
	}))
	handle("PUT /auth/me/avatar", s.Require(func(w http.ResponseWriter, r *http.Request) error {
		raw, err := photo.Read(w, r)
		if err != nil {
			return err
		}
		user, err := s.SetAvatar(r.Context(), PrincipalFrom(r.Context()), raw)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, user)
	}))
	handle("POST /auth/me/avatar/gravatar", s.Require(func(w http.ResponseWriter, r *http.Request) error {
		user, err := s.UseGravatar(r.Context(), PrincipalFrom(r.Context()))
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, user)
	}))
	handle("DELETE /auth/me/avatar", s.Require(func(w http.ResponseWriter, r *http.Request) error {
		if err := s.RemoveAvatar(r.Context(), PrincipalFrom(r.Context())); err != nil {
			return err
		}
		return httpx.NoContent(w)
	}))
	handle("GET /auth/sessions", s.Require(func(w http.ResponseWriter, r *http.Request) error {
		page, err := httpx.ParsePage(r)
		if err != nil {
			return err
		}
		list, err := s.Sessions(r.Context(), PrincipalFrom(r.Context()), page)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, list)
	}))
	handle("DELETE /auth/sessions/{id}", s.Require(func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		if err := s.RevokeSession(r.Context(), PrincipalFrom(r.Context()), id); err != nil {
			return err
		}
		return httpx.NoContent(w)
	}))
	handle("POST /auth/password-reset", httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		var in emailPayload
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		if err := s.RequestPasswordReset(r.Context(), in.Email); err != nil {
			return err
		}
		w.WriteHeader(http.StatusAccepted)
		return nil
	}))
	handle("POST /auth/password-reset/confirm", httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		var in struct {
			tokenInput
			Password string `json:"password"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		if err := s.ConfirmPasswordReset(r.Context(), in.Token, in.Password); err != nil {
			return err
		}
		return httpx.NoContent(w)
	}))
	handle("POST /auth/email-verification", s.Require(func(w http.ResponseWriter, r *http.Request) error {
		if err := s.RequestEmailVerification(r.Context(), PrincipalFrom(r.Context())); err != nil {
			return err
		}
		w.WriteHeader(http.StatusAccepted)
		return nil
	}))
	handle("POST /auth/email-verification/confirm", httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		var in struct {
			tokenInput
			Password string `json:"password"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		if err := s.ConfirmEmail(r.Context(), s.current(r), in.Token, in.Password); err != nil {
			return err
		}
		return httpx.NoContent(w)
	}))
}

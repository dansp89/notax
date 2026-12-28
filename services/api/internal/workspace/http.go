package workspace

import (
	"net/http"
	"time"

	"notax/api/internal/authentication"
	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/infrastructure/photo"
)

type nameInput struct {
	Name string `json:"name"`
}

type addMemberInput struct {
	Email string `json:"email"`
	Role  string `json:"role"`
}

type roleInput struct {
	Role string `json:"role"`
}

func (s *Service) Routes(handle func(pattern string, h http.HandlerFunc), require func(httpx.HandlerFunc) http.HandlerFunc) {
	user := func(r *http.Request) authentication.Principal { return authentication.PrincipalFrom(r.Context()) }

	handle("GET /workspaces", require(func(w http.ResponseWriter, r *http.Request) error {
		page, err := httpx.ParsePage(r)
		if err != nil {
			return err
		}
		list, err := s.List(r.Context(), user(r), page)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, list)
	}))
	handle("POST /workspaces", require(func(w http.ResponseWriter, r *http.Request) error {
		var in nameInput
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		out, err := s.Create(r.Context(), user(r), in.Name)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusCreated, out)
	}))
	handle("GET /workspaces/{id}", require(func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		out, err := s.Get(r.Context(), user(r), id)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("PATCH /workspaces/{id}", require(func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		var in nameInput
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		out, err := s.Rename(r.Context(), user(r), id, in.Name)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("DELETE /workspaces/{id}", require(func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		var in nameInput
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		if err := httpx.ExtendDeadlines(w, 3*time.Minute); err != nil {
			return err
		}
		if err := s.Delete(r.Context(), user(r), id, in.Name); err != nil {
			return err
		}
		return httpx.NoContent(w)
	}))
	handle("GET /workspaces/{id}/image", require(func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		content, err := s.Image(r.Context(), user(r), id)
		if err != nil {
			return err
		}
		return photo.Write(w, content)
	}))
	handle("PUT /workspaces/{id}/image", require(func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		raw, err := photo.Read(w, r)
		if err != nil {
			return err
		}
		out, err := s.SetImage(r.Context(), user(r), id, raw)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("DELETE /workspaces/{id}/image", require(func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		out, err := s.RemoveImage(r.Context(), user(r), id)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("GET /workspaces/{id}/members", require(func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		page, err := httpx.ParsePage(r)
		if err != nil {
			return err
		}
		list, err := s.Members(r.Context(), user(r), id, page)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, list)
	}))
	handle("POST /workspaces/{id}/members", require(func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		var in addMemberInput
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		out, err := s.AddMember(r.Context(), user(r), id, in.Email, in.Role)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusCreated, out)
	}))
	handle("PATCH /workspaces/{id}/members/{memberId}", require(func(w http.ResponseWriter, r *http.Request) error {
		id, memberID, err := memberPath(r)
		if err != nil {
			return err
		}
		var in roleInput
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		out, err := s.ChangeRole(r.Context(), user(r), id, memberID, in.Role)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("DELETE /workspaces/{id}/members/{memberId}", require(func(w http.ResponseWriter, r *http.Request) error {
		id, memberID, err := memberPath(r)
		if err != nil {
			return err
		}
		if err := s.RemoveMember(r.Context(), user(r), id, memberID); err != nil {
			return err
		}
		return httpx.NoContent(w)
	}))
	handle("GET /workspaces/{id}/invites", require(func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		page, err := httpx.ParsePage(r)
		if err != nil {
			return err
		}
		list, err := s.Invites(r.Context(), user(r), id, page)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, list)
	}))
	handle("POST /workspaces/{id}/invites", require(func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		var in addMemberInput
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		out, err := s.Invite(r.Context(), user(r), id, in.Email, in.Role)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusCreated, out)
	}))
	handle("DELETE /workspaces/{id}/invites/{inviteId}", require(func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		invite, err := httpx.PathID(r, "inviteId")
		if err != nil {
			return err
		}
		if err := s.CancelInvite(r.Context(), user(r), id, invite); err != nil {
			return err
		}
		return httpx.NoContent(w)
	}))
	handle("POST /invites/open", httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		var in struct {
			Token string `json:"token"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		out, err := s.OpenInvite(r.Context(), in.Token)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("POST /invites/accept", httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		var in AcceptInput
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		out, err := s.AcceptInvite(r.Context(), in)
		if err != nil {
			return err
		}
		if out == nil {
			return httpx.NoContent(w)
		}
		return authentication.Respond(w, http.StatusCreated, *out, in.ClientType != authentication.ClientMobile)
	}))
}

func memberPath(r *http.Request) (ws, member identity.ID, err error) {
	if ws, err = httpx.PathID(r, "id"); err != nil {
		return
	}
	member, err = httpx.PathID(r, "memberId")
	return
}

// Package transport expõe o módulo NFC-e por HTTP.
package transport

import (
	"errors"
	"io"
	"net/http"
	"time"

	"notax/api/internal/accounting"
	"notax/api/internal/authentication"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/bulk"
	"notax/api/internal/documents"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/modules/nfce/application"
)

const maxUpload = 25 << 20

type handler func(w http.ResponseWriter, r *http.Request, a application.Actor) error

func Routes(s *application.Service, handle func(string, http.HandlerFunc), require func(httpx.HandlerFunc) http.HandlerFunc) {
	scoped := func(h handler) http.HandlerFunc {
		return require(func(w http.ResponseWriter, r *http.Request) error {
			ws, err := httpx.Workspace(r)
			if err != nil {
				return err
			}
			return h(w, r, application.Actor{UserID: authentication.PrincipalFrom(r.Context()).User.ID, WorkspaceID: ws})
		})
	}

	handle("POST /nfce/captures", scoped(func(w http.ResponseWriter, r *http.Request, a application.Actor) error {
		var in application.CaptureInput
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		out, err := s.Capture(r.Context(), a, r.Header.Get("Idempotency-Key"), in)
		if err != nil {
			return err
		}
		status := http.StatusOK
		if out.Outcome == documents.OutcomeCreated {
			status = http.StatusCreated
		}
		return httpx.WriteJSON(w, status, out)
	}))
	handle("POST /nfce/sefaz/consultations/challenge", scoped(func(w http.ResponseWriter, r *http.Request, a application.Actor) error {
		out, err := s.StartSEFAZConsultation(r.Context(), a)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("POST /nfce/sefaz/consultations", scoped(func(w http.ResponseWriter, r *http.Request, a application.Actor) error {
		var in struct {
			SessionID string `json:"sessionId"`
			AccessKey string `json:"accessKey"`
			Captcha   string `json:"captcha"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		out, err := s.SubmitSEFAZConsultation(r.Context(), a, in.SessionID, in.AccessKey, in.Captcha)
		if err != nil {
			return err
		}
		status := http.StatusOK
		if out.Outcome == documents.OutcomeCreated {
			status = http.StatusCreated
		}
		return httpx.WriteJSON(w, status, out)
	}))
	handle("GET /nfce/photo-reader", scoped(func(w http.ResponseWriter, r *http.Request, a application.Actor) error {
		name, err := s.PhotoReaderName(r.Context(), a)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, map[string]string{"name": name})
	}))
	handle("POST /nfce/photo-reader", scoped(func(w http.ResponseWriter, r *http.Request, a application.Actor) error {
		if err := s.AuthorizePhoto(r.Context(), a); err != nil {
			return err
		}
		// Cobre o envio por rede móvel e a espera pela resposta do serviço.
		if err := httpx.ExtendDeadlines(w, 2*time.Minute); err != nil {
			return err
		}
		photo, err := io.ReadAll(http.MaxBytesReader(w, r.Body, application.MaxPhoto))
		if tooLarge := new(http.MaxBytesError); errors.As(err, &tooLarge) {
			return apperr.New(apperr.KindUnprocessable, "INVALID_IMAGE", "Envie uma foto JPEG de até 4 MB e 2600 pixels de lado.")
		}
		if err != nil {
			return apperr.New(apperr.KindInvalid, "UPLOAD_INTERRUPTED", "O envio foi interrompido. Tente novamente.")
		}
		q := r.URL.Query()
		out, err := s.ReadPhoto(r.Context(), photo, q.Get("live") == "true", q.Get("draft") == "true")
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, map[string]any{"accessKey": out.Key, "draft": out.Draft, "doubts": append([]int{}, out.Doubts...)})
	}))
	handle("POST /nfce/captures/batch", scoped(func(w http.ResponseWriter, r *http.Request, a application.Actor) error {
		var in struct {
			Items []application.BatchItem `json:"items"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		out, err := s.CaptureBatch(r.Context(), a, in.Items)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, map[string]any{"results": out})
	}))
	handle("POST /nfce/import/xml", scoped(func(w http.ResponseWriter, r *http.Request, a application.Actor) error {
		return importXML(s, w, r, a)
	}))
	handle("GET /nfce/documents", scoped(func(w http.ResponseWriter, r *http.Request, a application.Actor) error {
		page, err := httpx.ParsePage(r)
		if err != nil {
			return err
		}
		out, err := s.List(r.Context(), a, documents.Filter{
			Competence: r.URL.Query().Get("competence"), Status: r.URL.Query().Get("status"), Search: r.URL.Query().Get("q"),
		}, page)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("POST /nfce/documents/delete", scoped(func(w http.ResponseWriter, r *http.Request, a application.Actor) error {
		var in bulk.Selection[documents.Filter]
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		if err := httpx.ExtendDeadlines(w, 10*time.Minute); err != nil {
			return err
		}
		out, err := s.DeleteMany(r.Context(), a, in)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("GET /nfce/documents/{id}", scoped(func(w http.ResponseWriter, r *http.Request, a application.Actor) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		out, err := s.Get(r.Context(), a, id)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("PATCH /nfce/documents/{id}", scoped(func(w http.ResponseWriter, r *http.Request, a application.Actor) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		var in documents.Changes
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		out, err := s.Update(r.Context(), a, id, in)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("DELETE /nfce/documents/{id}", scoped(func(w http.ResponseWriter, r *http.Request, a application.Actor) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		if err := s.Delete(r.Context(), a, id); err != nil {
			return err
		}
		return httpx.NoContent(w)
	}))
	handle("POST /nfce/documents/{id}/retry", scoped(func(w http.ResponseWriter, r *http.Request, a application.Actor) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		out, err := s.Retry(r.Context(), a, id)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("GET /nfce/documents/{id}/pdf", scoped(func(w http.ResponseWriter, r *http.Request, a application.Actor) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		layout := accounting.Layout(r.URL.Query().Get("layout"))
		if layout == "" {
			layout = accounting.LayoutNotaX
		}
		name, data, err := s.PDF(r.Context(), a, id, layout)
		if err != nil {
			return err
		}
		httpx.Attachment(w, name, "application/pdf", int64(len(data)))
		_, _ = w.Write(data) // falha aqui significa conexão encerrada pelo cliente
		return nil
	}))
	handle("GET /nfce/documents/{id}/history", scoped(func(w http.ResponseWriter, r *http.Request, a application.Actor) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		page, err := httpx.ParsePage(r)
		if err != nil {
			return err
		}
		out, err := s.History(r.Context(), a, id, page)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("GET /nfce/documents/{id}/files", scoped(func(w http.ResponseWriter, r *http.Request, a application.Actor) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		out, err := s.Files(r.Context(), a, id)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
	}))
	handle("GET /nfce/documents/{id}/files/{fileId}", scoped(func(w http.ResponseWriter, r *http.Request, a application.Actor) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		fileID, err := httpx.PathID(r, "fileId")
		if err != nil {
			return err
		}
		f, data, err := s.Download(r.Context(), a, id, fileID)
		if err != nil {
			return err
		}
		httpx.Attachment(w, f.OriginalName, f.MediaType, int64(len(data)))
		_, _ = w.Write(data) // falha aqui significa conexão encerrada pelo cliente
		return nil
	}))
}

// importXML lê e processa um arquivo por vez, para limitar o uso de memória.
func importXML(s *application.Service, w http.ResponseWriter, r *http.Request, a application.Actor) error {
	ufs, err := s.AuthorizeImport(r.Context(), a)
	if err != nil {
		return err
	}
	// Envios por rede móvel podem passar do prazo padrão do servidor.
	if err := httpx.ExtendDeadlines(w, 2*time.Minute); err != nil {
		return err
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	form, err := r.MultipartReader()
	if err != nil {
		return apperr.New(apperr.KindInvalid, "INVALID_CONTENT_TYPE", "Use Content-Type multipart/form-data.")
	}
	results := []application.ImportResult{}
	for {
		part, err := form.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return uploadError(err)
		}
		if part.FormName() != "files" || part.FileName() == "" {
			return apperr.Validation(map[string]string{"files": "Envie os arquivos no campo files."})
		}
		if len(results) == application.MaxBatch {
			return apperr.Validation(map[string]string{"files": "Envie no máximo 50 arquivos por vez."})
		}
		upload := application.Upload{Name: part.FileName()}
		if upload.Data, err = io.ReadAll(io.LimitReader(part, application.MaxFileSize+1)); err != nil {
			return uploadError(err)
		}
		if len(upload.Data) > application.MaxFileSize {
			upload = application.Upload{Name: upload.Name, Err: apperr.New(apperr.KindUnprocessable, "FILE_TOO_LARGE", "O arquivo passa de 2 MB.")}
		}
		res, err := s.ImportXML(r.Context(), a, ufs, upload)
		if err != nil {
			return err
		}
		results = append(results, res)
	}
	if len(results) == 0 {
		return apperr.Validation(map[string]string{"files": "Envie pelo menos um arquivo."})
	}
	return httpx.WriteJSON(w, http.StatusOK, map[string]any{"results": results})
}

func uploadError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return apperr.New(apperr.KindInvalid, "UPLOAD_TOO_LARGE", "O envio passa de 25 MB. Divida os arquivos.")
	}
	return apperr.New(apperr.KindInvalid, "INVALID_UPLOAD", "O envio foi interrompido ou está malformado.")
}

package tests

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestWorkspaceImage(t *testing.T) {
	e := setup(t)
	owner, viewer, stranger := e.verified(), e.verified(), e.verified()
	path := "/workspaces/" + owner.workspace()
	owner.expect(201, "", owner.do("POST", path+"/members", m{"email": viewer.email, "role": "viewer"}))
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 40, 40)), nil); err != nil {
		t.Fatal(err)
	}
	check := func(c *client, method string, body []byte, want int) {
		t.Helper()
		if w := c.raw(method, path+"/image", body); w.Code != want {
			t.Errorf("%s: %d, esperado %d: %s", method, w.Code, want, w.Body)
		}
	}
	imageID := func() any { return owner.do("GET", path, nil).body["imageId"] }

	check(owner, "GET", nil, 404)
	check(owner, "PUT", []byte("<svg>"), 422)
	check(viewer, "PUT", b.Bytes(), 403)
	check(stranger, "PUT", b.Bytes(), 404)
	check(owner, "PUT", b.Bytes(), 200)
	first := imageID()
	check(owner, "PUT", b.Bytes(), 200)
	if first == nil || imageID() == first {
		t.Error("a troca deveria mudar o identificador")
	}
	if list := viewer.do("GET", "/workspaces", nil).items(); list[0].(m)["imageId"] == nil && list[1].(m)["imageId"] == nil {
		t.Errorf("%v", list)
	}
	check(viewer, "GET", nil, 200)
	check(stranger, "GET", nil, 404)
	check(viewer, "DELETE", nil, 403)
	check(stranger, "DELETE", nil, 404)
	check(owner, "DELETE", nil, 200)
	check(owner, "DELETE", nil, 200) // repetir não tem efeito
	// O logotipo em PNG continua transparente.
	logo := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	logo.Set(20, 20, color.NRGBA{R: 200, A: 255})
	b.Reset()
	if err := png.Encode(&b, logo); err != nil {
		t.Fatal(err)
	}
	check(owner, "PUT", b.Bytes(), 200)
	w := owner.raw("GET", path+"/image", nil)
	img, err := png.Decode(w.Body)
	if err != nil || w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("%v %v", err, w.Header())
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Error("o fundo deixou de ser transparente")
	}
	check(owner, "DELETE", nil, 200)
	if imageID() != nil {
		t.Error("imagem não removida")
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE action LIKE 'workspace.image_%'`); n != 5 {
		t.Errorf("%d registros", n)
	}
}

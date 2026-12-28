package server_test

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"strings"
	"testing"
)

func (c *client) picture(id string, raw []byte) int {
	c.t.Helper()
	req, _ := http.NewRequest("PUT", c.url+"/api/users/"+id+"/picture", bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

func square(side int) []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewGray(image.Rect(0, 0, side, side)))
	return b.Bytes()
}

func (c *client) myPicture() string {
	_, out := c.call("GET", "/api/session", nil)
	return out["user"].(obj)["picture"].(string)
}

func TestPictures(t *testing.T) {
	t.Parallel()
	owner := setup(t).login()
	_, out := owner.call("GET", "/api/session", nil)
	me := out["user"].(obj)["id"].(string)
	lim, other, admin := owner.add("Lim", "user", nil), owner.add("Other", "user", nil), owner.add("Adm", "admin", nil)
	u, a := owner.as("Lim", "pw"), owner.as("Adm", "pw")
	if owner.myPicture() != "" {
		t.Error("a picture from the start")
	}
	for _, x := range []struct {
		by   *client
		id   string
		raw  []byte
		want int
	}{{owner, me, square(128), 200}, {u, lim, square(64), 200}, {a, lim, square(64), 200}, {owner, admin, square(64), 200},
		{u, other, square(64), 403}, {u, me, square(64), 403}, {u, "none", square(64), 403}, {a, me, square(64), 403}, {owner, "none", square(64), 404},
		{owner, me, square(257), 400}, {owner, me, []byte("<svg onload=alert(1)>"), 400}, {owner, me, square(128)[:60], 400}, {owner, me, make([]byte, 600<<10), 400}} {
		if got := x.by.picture(x.id, x.raw); got != x.want {
			t.Errorf("%s with %d bytes: %d, want %d", x.id, len(x.raw), got, x.want)
		}
	}
	if !strings.HasPrefix(owner.myPicture(), "data:image/png;base64,") || u.myPicture() == "" {
		t.Error("the pictures aren't there")
	}
	u.want(403, "DELETE", "/api/users/"+me+"/picture", nil)
	owner.want(200, "DELETE", "/api/users/"+me+"/picture", nil)
	owner.want(200, "DELETE", "/api/users/"+me+"/picture", nil)
	if owner.myPicture() != "" {
		t.Error("still there")
	}
}

package hub

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/koaleygroup/nethra/internal/model"
)

func TestBootstrapAndSessionAuth(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.BootstrapAdmin("admin", "secret"); err != nil {
		t.Fatal(err)
	}
	if err := db.BootstrapAdmin("admin", "secret"); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(Handler(db))
	defer ts.Close()

	denied, err := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/devices", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := ts.Client().Do(denied)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("devices without session = %d", res.StatusCode)
	}

	loginBody, _ := json.Marshal(map[string]string{"username": "admin", "password": "secret"})
	loginReq, err := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/auth/login", bytes.NewReader(loginBody))
	if err != nil {
		t.Fatal(err)
	}
	loginReq.Header.Set("Content-Type", "application/json")
	loginRes, err := ts.Client().Do(loginReq)
	if err != nil {
		t.Fatal(err)
	}
	defer loginRes.Body.Close()
	if loginRes.StatusCode != http.StatusOK {
		t.Fatalf("login = %d", loginRes.StatusCode)
	}
	var cookie *http.Cookie
	for _, c := range loginRes.Cookies() {
		if c.Name == sessionCookie {
			cookie = c
		}
	}
	if cookie == nil {
		t.Fatal("missing session cookie")
	}

	meReq, err := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/auth/me", nil)
	if err != nil {
		t.Fatal(err)
	}
	meReq.AddCookie(cookie)
	meRes, err := ts.Client().Do(meReq)
	if err != nil {
		t.Fatal(err)
	}
	defer meRes.Body.Close()
	if meRes.StatusCode != http.StatusOK {
		t.Fatalf("me = %d", meRes.StatusCode)
	}
}

func TestPushKeyScopedAndDeniedOnReads(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.BootstrapAdmin("admin", "secret"); err != nil {
		t.Fatal(err)
	}
	admin, err := db.AuthenticateUser("admin", "secret")
	if err != nil {
		t.Fatal(err)
	}
	agent, err := db.CreateAgent("Lab", "Basement", "test agent", "lab", admin.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	minted, err := db.MintAgentToken(agent.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(Handler(db))
	defer ts.Close()

	regBody, _ := json.Marshal(Registration{Agent: Agent{ID: "lab", Name: "nethra", Version: "test"}, Networks: []string{"eth0"}})
	regReq, err := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/register", bytes.NewReader(regBody))
	if err != nil {
		t.Fatal(err)
	}
	regReq.Header.Set("Authorization", "Bearer "+minted.Key)
	regReq.Header.Set("Content-Type", "application/json")
	regRes, err := ts.Client().Do(regReq)
	if err != nil {
		t.Fatal(err)
	}
	regRes.Body.Close()
	if regRes.StatusCode != http.StatusOK {
		t.Fatalf("register = %d", regRes.StatusCode)
	}

	pushBody, _ := json.Marshal(Push{
		AgentID: "lab",
		Devices: []model.Device{{ID: "aa:bb:cc:dd:ee:ff", MAC: "aa:bb:cc:dd:ee:ff", Type: "unknown"}},
	})
	pushReq, err := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/push", bytes.NewReader(pushBody))
	if err != nil {
		t.Fatal(err)
	}
	pushReq.Header.Set("Authorization", "Bearer "+minted.Key)
	pushReq.Header.Set("Content-Type", "application/json")
	pushRes, err := ts.Client().Do(pushReq)
	if err != nil {
		t.Fatal(err)
	}
	pushRes.Body.Close()
	if pushRes.StatusCode != http.StatusOK {
		t.Fatalf("push = %d", pushRes.StatusCode)
	}

	denied, err := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/devices", nil)
	if err != nil {
		t.Fatal(err)
	}
	denied.Header.Set("Authorization", "Bearer "+minted.Key)
	got, err := ts.Client().Do(denied)
	if err != nil {
		t.Fatal(err)
	}
	got.Body.Close()
	if got.StatusCode != http.StatusUnauthorized {
		t.Fatalf("push key on GET devices = %d", got.StatusCode)
	}

	wrongBody, _ := json.Marshal(Push{AgentID: "other"})
	wrongReq, err := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/push", bytes.NewReader(wrongBody))
	if err != nil {
		t.Fatal(err)
	}
	wrongReq.Header.Set("Authorization", "Bearer "+minted.Key)
	wrongReq.Header.Set("Content-Type", "application/json")
	wrongRes, err := ts.Client().Do(wrongReq)
	if err != nil {
		t.Fatal(err)
	}
	wrongRes.Body.Close()
	if wrongRes.StatusCode != http.StatusForbidden {
		t.Fatalf("mismatched agent push = %d", wrongRes.StatusCode)
	}
}

func TestUserAgentACL(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.BootstrapAdmin("admin", "secret"); err != nil {
		t.Fatal(err)
	}
	admin, _ := db.AuthenticateUser("admin", "secret")
	user, err := db.CreateUser("viewer", "secret", RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	a1, err := db.CreateAgent("One", "", "", "one", admin.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	a2, err := db.CreateAgent("Two", "", "", "two", admin.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Ingest(a1.ID, []model.Device{{ID: "aa:bb:cc:dd:ee:01", MAC: "aa:bb:cc:dd:ee:01"}}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Ingest(a2.ID, []model.Device{{ID: "aa:bb:cc:dd:ee:02", MAC: "aa:bb:cc:dd:ee:02"}}, nil); err != nil {
		t.Fatal(err)
	}
	if err := db.BindAgent(user.ID, a1.ID); err != nil {
		t.Fatal(err)
	}
	ids, err := db.BoundAgentIDs(user)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != a1.ID {
		t.Fatalf("bound = %+v", ids)
	}
	devices, err := db.DevicesFiltered("", ids)
	if err != nil || len(devices) != 1 || devices[0].AgentID != a1.ID {
		t.Fatalf("devices = %+v %v", devices, err)
	}
}

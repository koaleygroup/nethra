package hub

import (
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/koaleygroup/nethra/internal/model"
)

func TestSQLPlaceholders(t *testing.T) {
	db := &DB{postgres: true}
	if got := db.sql("SELECT ? AND ?"); got != "SELECT $1 AND $2" {
		t.Fatalf("sql = %s", got)
	}
	if got := (&DB{}).sql("SELECT ?"); got != "SELECT ?" {
		t.Fatalf("sqlite = %s", got)
	}
}

func TestPostgresRoundTrip(t *testing.T) {
	dsn := os.Getenv("NETHRA_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("NETHRA_TEST_POSTGRES is not set")
	}
	db, err := OpenDriver("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.Register(Registration{Agent: Agent{ID: "lab", Name: "lab"}}, time.Unix(1_700_000_000, 0).UTC()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Ingest("lab", []model.Device{{ID: "aa:bb:cc:dd:ee:ff", MAC: "aa:bb:cc:dd:ee:ff", Type: "unknown"}}, nil); err != nil {
		t.Fatal(err)
	}
	devices, err := db.Devices("lab")
	if err != nil || len(devices) != 1 || devices[0].ID != "lab|aa:bb:cc:dd:ee:ff" {
		t.Fatalf("devices = %+v %v", devices, err)
	}
}

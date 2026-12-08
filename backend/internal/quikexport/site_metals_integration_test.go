//go:build integration

package quikexport

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Best offer and bid per instrument of the metals class, from today's active
// orders only; every current instrument of the class is listed, with or
// without orders; other classes and participants never show.
func TestSiteMetalQuotesBestOfferAndBid(t *testing.T) {
	dsn := os.Getenv("QUIK_ORDERS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("disposable QUIK_ORDERS_TEST_DATABASE_URL required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var name string
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&name); err != nil || !strings.HasSuffix(name, "_test") {
		t.Fatal("disposable database name must end in _test", name, err)
	}
	_, err = pool.Exec(ctx, `DROP TABLE IF EXISTS public."Orders", public."Securities";
CREATE TABLE public."Securities" ("TradeDate" timestamp,"ClassCode" text,"SecCode" text,"SecShortName" text,"SecFullName" text);
INSERT INTO public."Securities" VALUES
(date_trunc('day', now() AT TIME ZONE 'Asia/Bishkek'),'QME_MTL','KA01','Золото 1 гр','Сертификат 1 гр'),
(date_trunc('day', now() AT TIME ZONE 'Asia/Bishkek'),'QME_MTL','KA05','Золото 5 гр','Сертификат 5 гр'),
(date_trunc('day', now() AT TIME ZONE 'Asia/Bishkek') - interval '30 days','QME_MTL','OLD1','Снят','Снят'),
(date_trunc('day', now() AT TIME ZONE 'Asia/Bishkek'),'LIST_GBA','GBA1','Облигация','Облигация');
CREATE TABLE public."Orders" ("OrderNum" numeric,"ClassCode" text,"TradeDate" timestamp,"SecCode" text,"FirmId" text,"Operation" text,"State" text,"Qty" numeric,"Balance" numeric,"Price" numeric);
INSERT INTO public."Orders"
SELECT n, c, date_trunc('day', now() AT TIME ZONE 'Asia/Bishkek') - (ago || ' days')::interval, s, 'FIRM'||n, op, st, q, b, p FROM (VALUES
 (1,'QME_MTL','KA01','Продажа','Активна',5,3,10500,0),
 (2,'QME_MTL','KA01','Продажа','Активна',2,2,10500,0),
 (3,'QME_MTL','KA01','Продажа','Активна',9,9,11000,0),
 (4,'QME_MTL','KA01','Купля','Активна',4,4,10000,0),
 (5,'QME_MTL','KA01','Купля','Активна',1,1,9000,0),
 (6,'QME_MTL','KA01','Купля','Исполнена',7,0,12000,0),
 (7,'QME_MTL','KA01','Купля','Активна',8,0,10200,0),
 (8,'QME_MTL','KA01','Продажа','Активна',1,1,9999,1),
 (9,'LIST_GBA','GBA1','Купля','Активна',1,1,99,0)) v(n, c, s, op, st, q, b, p, ago);`)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := NewStore(pool).ListSiteMetalQuotes(ctx, "QME_MTL", "Активна")
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, len(rows))
	for i, r := range rows {
		var m map[string]any
		_ = json.Unmarshal(r, &m)
		b, _ := json.Marshal(m)
		got[i] = string(b)
	}
	want := []string{
		`{"BidPrice":10000,"BidQty":4,"OfferPrice":10500,"OfferQty":5,"SecCode":"KA01","SecFullName":"Сертификат 1 гр","SecShortName":"Золото 1 гр"}`,
		`{"BidPrice":null,"BidQty":null,"OfferPrice":null,"OfferQty":null,"SecCode":"KA05","SecFullName":"Сертификат 5 гр","SecShortName":"Золото 5 гр"}`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, r := range rows {
		if strings.Contains(string(r), "FIRM") || strings.Contains(string(r), "OrderNum") {
			t.Fatal("a participant reached the site:", string(r))
		}
	}

	store := NewStore(pool)
	store.SetServedClasses(func(context.Context) ([]string, error) { return []string{"LIST_GBA"}, nil })
	if rows, err := store.ListSiteMetalQuotes(ctx, "QME_MTL", "Активна"); err != nil || len(rows) != 0 {
		t.Fatalf("a class outside the served classes must give nothing: %d %v", len(rows), err)
	}
}

package quikexport

import (
	"context"
	"encoding/json"
	"strings"
)

// MaxSiteQuotes bounds one answer of the website quotes.
const MaxSiteQuotes = 5000

// siteQuoteRows are the website quotes (поручение пользователя 04.12.2026):
// today's active Orders rows of every firm in the served classes, each only
// SecCode, SecShortName, SecFullName, Operation, Qty, Price and Value. No column
// names the participant. Operation is in English: Купля → Buy, Продажа → Sell
// (the only values in Orders on 04.12.2026); another value stays as stored.
// The names come from Securities by ClassCode and SecCode (a SecCode can be in
// several classes with different names), its latest TradeDate; none → null.
const siteQuoteRows = `SELECT json_build_object('SecCode', o."SecCode",
'SecShortName', s."SecShortName", 'SecFullName', s."SecFullName",
'Operation', CASE btrim(o."Operation"::text) WHEN 'Купля' THEN 'Buy' WHEN 'Продажа' THEN 'Sell' ELSE o."Operation"::text END,
'Qty', o."Qty", 'Price', o."Price", 'Value', o."Value")
FROM public."Orders" o
LEFT JOIN LATERAL (SELECT x."SecShortName", x."SecFullName" FROM public."Securities" x
  WHERE btrim(x."ClassCode"::text)=btrim(o."ClassCode"::text) AND btrim(x."SecCode"::text)=btrim(o."SecCode"::text)
  ORDER BY x."TradeDate" DESC LIMIT 1) s ON true
WHERE btrim(o."State"::text)=$1
AND o."TradeDate"::date=(now() AT TIME ZONE 'Asia/Bishkek')::date
AND ($2::text='' OR btrim(o."SecCode"::text)=$2)
AND ($3::text[] IS NULL OR btrim(o."ClassCode"::text)=ANY($3::text[]))
ORDER BY btrim(o."SecCode"::text), o."Price" DESC NULLS LAST, o."OrderNum"
LIMIT $4`

// ListSiteQuotes returns the website quotes in State activeState, of one
// SecCode when secCode is not empty.
func (s *Store) ListSiteQuotes(ctx context.Context, activeState, secCode string) ([]json.RawMessage, error) {
	out := []json.RawMessage{}
	if s == nil || s.pool == nil {
		return out, ErrNotConfigured
	}
	classes, err := s.servedClasses(ctx)
	if err != nil {
		return out, err
	}
	rows, err := s.pool.Query(ctx, siteQuoteRows, activeState, strings.TrimSpace(secCode), classes, MaxSiteQuotes)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw json.RawMessage
		if err := rows.Scan(&raw); err != nil {
			return out, err
		}
		out = append(out, append(json.RawMessage(nil), raw...))
	}
	return out, rows.Err()
}

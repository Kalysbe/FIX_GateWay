package quikexport

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
)

// siteMetalQuoteRows are the website quotes of the precious metals sector
// (поручение пользователя 07.12.2026): a row per instrument of the class — the
// current Securities of the class, latest TradeDate, and any instrument with
// orders today — with the best offer and the best bid of today's active
// Orders of every firm. Offer: the lowest price of Продажа and the sum of
// Balance at it; bid: the highest price of Купля and the sum of Balance at it.
// No side → null. Orders without a price or with nothing left (Balance 0) do
// not count, as in the broker order book. No column names the participant.
const siteMetalQuoteRows = `WITH sec AS (
  SELECT DISTINCT ON (btrim(s."SecCode"::text)) btrim(s."SecCode"::text) AS code, s."SecShortName", s."SecFullName"
  FROM public."Securities" s
  WHERE btrim(s."ClassCode"::text)=$1
    AND s."TradeDate"=(SELECT max(x."TradeDate") FROM public."Securities" x WHERE btrim(x."ClassCode"::text)=$1)
  ORDER BY btrim(s."SecCode"::text)),
o AS (
  SELECT btrim(o."SecCode"::text) AS code, btrim(o."Operation"::text) AS op, o."Price" AS price, o."Balance" AS bal
  FROM public."Orders" o
  WHERE btrim(o."ClassCode"::text)=$1 AND btrim(o."State"::text)=$2
    AND o."TradeDate"::date=(now() AT TIME ZONE 'Asia/Bishkek')::date
    AND o."Price">0 AND o."Balance">0),
best AS (
  SELECT code, min(price) FILTER (WHERE op='Продажа') AS offer, max(price) FILTER (WHERE op='Купля') AS bid
  FROM o GROUP BY code),
codes AS (SELECT code FROM sec UNION SELECT code FROM best)
SELECT json_build_object('SecCode', c.code, 'SecShortName', sec."SecShortName", 'SecFullName', sec."SecFullName",
  'OfferQty', (SELECT sum(o.bal) FROM o WHERE o.code=c.code AND o.op='Продажа' AND o.price=b.offer), 'OfferPrice', b.offer,
  'BidQty', (SELECT sum(o.bal) FROM o WHERE o.code=c.code AND o.op='Купля' AND o.price=b.bid), 'BidPrice', b.bid)
FROM codes c LEFT JOIN sec ON sec.code=c.code LEFT JOIN best b ON b.code=c.code
ORDER BY c.code
LIMIT $3`

// ListSiteMetalQuotes returns the precious metals quotes of one class. A
// class outside the served classes ("Классы QUIK") gives no rows.
func (s *Store) ListSiteMetalQuotes(ctx context.Context, classCode, activeState string) ([]json.RawMessage, error) {
	out := []json.RawMessage{}
	if s == nil || s.pool == nil {
		return out, ErrNotConfigured
	}
	classCode = strings.TrimSpace(classCode)
	classes, err := s.servedClasses(ctx)
	if err != nil {
		return out, err
	}
	if classes != nil && !slices.Contains(classes, classCode) {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, siteMetalQuoteRows, classCode, activeState, MaxSiteQuotes)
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

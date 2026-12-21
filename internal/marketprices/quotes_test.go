package marketprices

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (fn roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func reply(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}

const sample = `{"core":{"primary":"divine"},"lines":[{"name":"Sacrosanctum","baseType":"Corvus Mantle","primaryValue":0.0169,"listingCount":2631,"corrupted":false},{"name":"Sacrosanctum","baseType":"Runemastered Corvus Mantle","primaryValue":1.55,"variant":"test","corrupted":true}]}`

func testClient(t *testing.T, fn roundTrip) client {
	return client{&http.Client{Transport: fn}, t.TempDir(), time.Now}
}
func TestPricesBothProviders(t *testing.T) {
	c := testClient(t, func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("User-Agent") == "" || strings.Contains(r.URL.String(), "Sacrosanctum") {
			t.Error("некорректный запрос", r.URL)
		}
		if r.URL.Host == "poe.ninja" {
			return reply(200, sample), nil
		}
		if r.URL.Host != "api.poe2scout.com" || r.URL.Query().Get("referenceCurrency") != "divine" {
			t.Error(r.URL)
		}
		page := r.URL.Query().Get("page")
		return reply(200, fmt.Sprintf(`{"CurrentPage":%s,"Total":2,"Pages":2,"Items":[{"Name":"Sacrosanctum","Type":"Corvus Mantle","CurrentPrice":0.0%s,"CurrentQuantity":5}]}`, page, page)), nil
	})
	q := Request{League: "A B", Category: "armour", Refresh: true, Query: "Sacrosanctum"}
	result, err := c.lookup(t.Context(), q)
	if err != nil || len(result.Quotes) != 4 || result.Quotes[3].Base != "Runemastered Corvus Mantle" || result.Quotes[3].Variant != "test" {
		t.Fatal(result, err)
	}
	q.Base = "corvus mantle"
	q.Limit = 1
	q.Offset = 1
	q.Refresh = false
	cached, _ := c.lookup(t.Context(), q)
	if cached.Total != 3 || len(cached.Quotes) != 1 || cached.Quotes[0].Corrupted != nil || cached.Feeds[0].Status != "cached" {
		t.Fatal(cached)
	}
	q.League = "Standard"
	missing, _ := c.lookup(t.Context(), q)
	if missing.Total != 0 || missing.Feeds[0].Status != "missing" {
		t.Fatal(missing)
	}
}
func TestPriceCacheAndFailure(t *testing.T) {
	var calls atomic.Int32
	c := testClient(t, func(r *http.Request) (*http.Response, error) {
		switch calls.Add(1) {
		case 1:
			response := reply(200, sample)
			response.Header.Set("Cache-Control", "public, max-age=3600")
			response.Header.Set("ETag", "etag")
			return response, nil
		case 2:
			if r.Header.Get("If-None-Match") != "etag" {
				t.Error("нет условного запроса")
			}
			return reply(304, ""), nil
		case 3:
			response := reply(429, "")
			response.Header.Set("Retry-After", "320")
			return response, nil
		}
		return reply(200, "{}"), nil
	})
	clock := time.Now()
	c.now = func() time.Time { return clock }
	q := Request{League: "Standard", Category: "armour", Source: "ninja"}
	check := func(want string, n int32) {
		t.Helper()
		r, err := c.lookup(t.Context(), q)
		if err != nil || r.Feeds[0].Status != want || calls.Load() != n {
			t.Fatal(r, err, calls.Load())
		}
		if n > 0 && len(r.Quotes) != 2 {
			t.Fatal("утрачены старые цены")
		}
	}
	check("missing", 0)
	q.Refresh = true
	check("updated", 1)
	clock = clock.Add(20 * time.Minute)
	check("cached", 1)
	clock = clock.Add(time.Hour)
	check("updated", 2)
	clock = clock.Add(time.Hour)
	check("stale", 3)
	clock = clock.Add(time.Minute)
	check("stale", 3)
	clock = clock.Add(time.Hour)
	check("stale", 4)
}

func TestIncompleteScoutDoesNotReplaceCache(t *testing.T) {
	fail := false
	c := testClient(t, func(r *http.Request) (*http.Response, error) {
		if fail {
			return reply(200, `{"CurrentPage":1,"Total":4,"Pages":1,"Items":[]}`), nil
		}
		return reply(200, `{"CurrentPage":1,"Total":2,"Pages":1,"Items":[{"Name":"A","Type":"B","CurrentPrice":1.5},{"Name":"C","Type":"D","CurrentPrice":null}]}`), nil
	})
	q := Request{League: "Standard", Category: "weapon", Source: "scout", Refresh: true}
	r, err := c.lookup(t.Context(), q)
	if err != nil || r.Total != 1 {
		t.Fatal(r, err)
	}
	fail = true
	c.now = func() time.Time { return time.Now().Add(time.Hour) }
	r, err = c.lookup(t.Context(), q)
	if err != nil || r.Total != 1 || r.Feeds[0].Status != "stale" || r.Feeds[0].Warning == "" {
		t.Fatal(r, err)
	}
}

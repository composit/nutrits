package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

type setCall struct {
	userID     int
	day        time.Time
	incomplete bool
}

// fakeDays is an in-memory incompleteDaysStore keyed by YYYY-MM-DD.
type fakeDays struct {
	days    map[string]bool
	listErr error
	setErr  error
	sets    []setCall
}

func (f *fakeDays) ListIncomplete(ctx context.Context, userID int, from, to time.Time) ([]time.Time, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	var out []time.Time
	for k := range f.days {
		d, err := time.Parse(dayLayout, k)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b time.Time) int { return a.Compare(b) })
	return out, nil
}

func (f *fakeDays) SetIncomplete(ctx context.Context, userID int, day time.Time, incomplete bool) error {
	f.sets = append(f.sets, setCall{userID, day, incomplete})
	if f.setErr != nil {
		return f.setErr
	}
	if f.days == nil {
		f.days = map[string]bool{}
	}
	if incomplete {
		f.days[day.Format(dayLayout)] = true
	} else {
		delete(f.days, day.Format(dayLayout))
	}
	return nil
}

func doDays(t *testing.T, h *DaysHandler, method, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/days/incomplete", strings.NewReader(body))
	req = req.WithContext(middleware.WithUserID(req.Context(), 7))
	rr := httptest.NewRecorder()
	if method == http.MethodGet {
		h.ListIncomplete(rr, req)
	} else {
		h.SetIncomplete(rr, req)
	}
	return rr
}

func decodeDays(t *testing.T, rr *httptest.ResponseRecorder) []string {
	t.Helper()
	var resp incompleteDaysResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response %q: %v", rr.Body.String(), err)
	}
	return resp.Days
}

// TestDaysList verifies GET returns the stored days in order, and [] when empty.
func TestDaysList(t *testing.T) {
	h := NewDaysHandler(&fakeDays{})
	rr := doDays(t, h, http.MethodGet, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rr.Code)
	}
	if got := strings.TrimSpace(rr.Body.String()); got != `{"days":[]}` {
		t.Fatalf("want empty days array, got %s", got)
	}

	h = NewDaysHandler(&fakeDays{days: map[string]bool{"2026-10-21": true, "2026-10-20": true}})
	rr = doDays(t, h, http.MethodGet, "")
	got := decodeDays(t, rr)
	if strings.Join(got, ",") != "2026-10-20,2026-10-21" {
		t.Fatalf("unexpected days: %v", got)
	}
}

// TestDaysSetAndUnset verifies PUT marks and unmarks a day and returns the updated list.
func TestDaysSetAndUnset(t *testing.T) {
	fake := &fakeDays{}
	h := NewDaysHandler(fake)

	rr := doDays(t, h, http.MethodPut, `{"date":"2026-10-20","incomplete":true}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", rr.Code, rr.Body.String())
	}
	if got := decodeDays(t, rr); len(got) != 1 || got[0] != "2026-10-20" {
		t.Fatalf("unexpected days after set: %v", got)
	}
	if len(fake.sets) != 1 || fake.sets[0].userID != 7 || !fake.sets[0].incomplete ||
		fake.sets[0].day.Format(dayLayout) != "2026-10-20" {
		t.Fatalf("unexpected store call: %+v", fake.sets)
	}

	rr = doDays(t, h, http.MethodPut, `{"date":"2026-10-20","incomplete":false}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rr.Code)
	}
	if got := decodeDays(t, rr); len(got) != 0 {
		t.Fatalf("want no days after unset, got %v", got)
	}
}

// TestDaysSet_BadRequest verifies malformed PUT bodies are rejected before reaching the store.
func TestDaysSet_BadRequest(t *testing.T) {
	cases := map[string]string{
		"bad body":           `{not json`,
		"bad date":           `{"date":"10/20/2026","incomplete":true}`,
		"impossible date":    `{"date":"2026-02-30","incomplete":true}`,
		"missing date":       `{"incomplete":true}`,
		"missing incomplete": `{"date":"2026-10-20"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			fake := &fakeDays{}
			rr := doDays(t, NewDaysHandler(fake), http.MethodPut, body)
			if rr.Code != http.StatusBadRequest {
				t.Fatalf("want 400, got %d", rr.Code)
			}
			if len(fake.sets) != 0 {
				t.Fatalf("store should not be called, got %+v", fake.sets)
			}
		})
	}
}

// TestDays_StoreErrors verifies store failures surface as 500.
func TestDays_StoreErrors(t *testing.T) {
	boom := errors.New("boom")

	rr := doDays(t, NewDaysHandler(&fakeDays{listErr: boom}), http.MethodGet, "")
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("GET: want 500, got %d", rr.Code)
	}
	rr = doDays(t, NewDaysHandler(&fakeDays{setErr: boom}), http.MethodPut, `{"date":"2026-10-20","incomplete":true}`)
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("PUT: want 500, got %d", rr.Code)
	}
}

package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
)

const testStaffPIN = "4821"

// newStaff adds a receiver and returns its ID and username.
func (ts *TestSuiteData) newStaff() (string, string) {
	username := strings.ToLower(strings.ReplaceAll(ts.uniqueName("staff"), " ", "-"))
	if len(username) > 32 {
		username = username[len(username)-32:]
	}
	w := ts.doRequest(http.MethodPost, "/api/v1/staff", map[string]interface{}{"name": "Sample Staff", "username": username, "pin": testStaffPIN})
	ts.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
	return ts.decode(w)["id"].(string), username
}

// staffSession logs a staff member in and returns the session cookie, or nil, with the status.
func (ts *TestSuiteData) staffSession(username, pin string) (*http.Cookie, int) {
	w := ts.doRequestWithKey(http.MethodPost, "/api/v1/receiving/login", map[string]interface{}{"username": username, "pin": pin}, "", "")
	for _, c := range w.Result().Cookies() {
		if c.Name == StaffCookie && c.Value != "" {
			return c, w.Code
		}
	}
	return nil, w.Code
}

func (ts *TestSuiteData) TestStaffLogin() {
	tests := []struct {
		name       string
		beforeTest func(id, username string)
		pin        string
		expected   int
	}{
		{name: "the right PIN opens the receiving screen", pin: testStaffPIN, expected: http.StatusOK},
		{name: "a wrong PIN is refused", pin: "0000", expected: http.StatusUnauthorized},
		{
			name: "five wrong PINs lock the login, even for the right PIN",
			beforeTest: func(_, username string) {
				for i := 0; i < 5; i++ {
					ts.staffSession(username, "0000")
				}
			},
			pin:      testStaffPIN,
			expected: http.StatusTooManyRequests,
		},
		{
			name: "a switched-off staff member can't log in",
			beforeTest: func(id, _ string) {
				ts.Require().Equal(http.StatusOK, ts.doRequest(http.MethodPatch, "/api/v1/staff/"+id, map[string]interface{}{"is_active": false}).Code)
			},
			pin:      testStaffPIN,
			expected: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			id, username := ts.newStaff()
			if tt.beforeTest != nil {
				tt.beforeTest(id, username)
			}
			cookie, status := ts.staffSession(username, tt.pin)
			ts.Equal(tt.expected, status)
			if tt.expected == http.StatusOK {
				ts.Require().NotNil(cookie)
				ts.True(cookie.HttpOnly)
				ts.Equal(http.StatusOK, ts.asOwner(cookie, http.MethodGet, "/api/v1/receiving/orders", nil).Code)
			} else {
				ts.Nil(cookie)
			}
		})
	}
}

func (ts *TestSuiteData) TestReceivingMe() {
	ts.Run("a staff login comes first on a device where the owner is also logged in", func() {
		_, username := ts.newStaff()
		staffCookie, _ := ts.staffSession(username, testStaffPIN)
		ownerCookie, _ := ts.ownerSession(testOwnerPassword)
		ts.Require().NotNil(staffCookie)
		ts.Require().NotNil(ownerCookie)

		req := ts.jsonRequest(http.MethodGet, "/api/v1/receiving/me", nil)
		req.AddCookie(ownerCookie)
		req.AddCookie(staffCookie)
		w := httptest.NewRecorder()
		testRouter.ServeHTTP(w, req)
		ts.Require().Equal(http.StatusOK, w.Code)
		ts.Equal("Sample Staff", ts.decode(w)["name"])
	})
}

func (ts *TestSuiteData) TestStaffCannotAdmin() {
	ts.Run("staff can't add products, see orders with costs or manage staff", func() {
		_, username := ts.newStaff()
		cookie, _ := ts.staffSession(username, testStaffPIN)
		ts.Require().NotNil(cookie)

		product := map[string]interface{}{"sku": randomSKU(), "name": "Sample Item", "category": "test", "unit_type": "unit", "unit_price_kobo": 100_000}
		ts.Equal(http.StatusUnauthorized, ts.asOwner(cookie, http.MethodPost, "/api/v1/products", product).Code)
		ts.Equal(http.StatusUnauthorized, ts.asOwner(cookie, http.MethodGet, "/api/v1/staff", nil).Code)
		ts.Equal(http.StatusUnauthorized, ts.asOwner(cookie, http.MethodGet, "/api/v1/deliveries/to-check", nil).Code)

		ts.newOrder(true)
		w := ts.asOwner(cookie, http.MethodGet, "/api/v1/receiving/orders", nil)
		ts.Require().Equal(http.StatusOK, w.Code)
		ts.NotContains(w.Body.String(), "unit_cost_kobo")
	})
}

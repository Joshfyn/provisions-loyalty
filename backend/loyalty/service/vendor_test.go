package service

import (
	"net/http"
	"strconv"
)

func (ts *TestSuiteData) TestSetVendorFeedback() {
	tests := []struct {
		name       string
		args       map[string]interface{}
		send       bool
		expected   int
		expectedFn func(f orderFixture, order map[string]interface{})
	}{
		{
			name:     "rates the vendor for a sent inbound, and a second rating replaces the first",
			args:     map[string]interface{}{"rating": 4, "comment": "Came a day late"},
			send:     true,
			expected: http.StatusOK,
			expectedFn: func(f orderFixture, order map[string]interface{}) {
				ts.EqualValues(4, order["feedback"].(map[string]interface{})["rating"])
				ts.Equal("Came a day late", order["feedback"].(map[string]interface{})["comment"])

				w := ts.doRequest(http.MethodPut, "/api/v1/purchase-orders/"+f.OrderID+"/feedback", map[string]interface{}{"rating": 2})
				ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
				vendor := ts.decode(w)["vendor"].(map[string]interface{})
				ts.EqualValues(2, vendor["average_rating"])
				ts.EqualValues(1, vendor["rating_count"])
				ts.Equal("example123@example.com", vendor["email"])
			},
		},
		{
			name:     "a draft can't be rated yet",
			args:     map[string]interface{}{"rating": 5},
			expected: http.StatusConflict,
		},
		{
			name:     "a rating is 1 to 5",
			args:     map[string]interface{}{"rating": 6},
			send:     true,
			expected: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			f := ts.newOrder(tt.send)
			w := ts.doRequest(http.MethodPut, "/api/v1/purchase-orders/"+f.OrderID+"/feedback", tt.args)
			ts.Require().Equal(tt.expected, w.Code, w.Body.String())
			if tt.expectedFn != nil {
				tt.expectedFn(f, ts.decode(w))
			}
		})
	}
}

func (ts *TestSuiteData) TestSetOrderNotes() {
	ts.Run("saves notes on any inbound, and an empty note clears them", func() {
		f := ts.newOrder(true)
		path := "/api/v1/purchase-orders/" + f.OrderID
		w := ts.doRequest(http.MethodPatch, path, map[string]interface{}{"notes": "Pay on delivery"})
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		ts.Equal("Pay on delivery", ts.decode(w)["notes"])

		w = ts.doRequest(http.MethodPatch, path, map[string]interface{}{"notes": ""})
		ts.Require().Equal(http.StatusOK, w.Code)
		ts.Nil(ts.decode(w)["notes"])
	})
}

func (ts *TestSuiteData) TestUpdateSupplier() {
	tests := []struct {
		name       string
		args       map[string]interface{}
		expected   int
		expectedFn func(body map[string]interface{})
	}{
		{
			name:     "adds a phone number and keeps the email",
			args:     map[string]interface{}{"phone_number": "08012345602"},
			expected: http.StatusOK,
			expectedFn: func(body map[string]interface{}) {
				ts.Equal("+2348012345602", body["phone_number"])
				ts.Equal("example123@example.com", body["email"])
			},
		},
		{
			name:     "can't leave the vendor with no way to reach them",
			args:     map[string]interface{}{"email": ""},
			expected: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			id := strconv.FormatInt(ts.newSupplier(), 10)
			w := ts.doRequest(http.MethodPatch, "/api/v1/suppliers/"+id, tt.args)
			ts.Require().Equal(tt.expected, w.Code, w.Body.String())
			if tt.expectedFn != nil {
				tt.expectedFn(ts.decode(w))
			}
		})
	}
}

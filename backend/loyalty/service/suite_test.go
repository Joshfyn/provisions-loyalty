package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/suite"
)

// TestRun runs the testify suite against the database set up in TestMain.
func TestRun(t *testing.T) {
	suite.Run(t, new(TestSuiteData))
}

// TestSuiteData holds the API tests written from PL-20 on.
type TestSuiteData struct {
	suite.Suite
}

// SetupSuite skips the suite when no test database is configured.
func (ts *TestSuiteData) SetupSuite() {
	if testPool == nil {
		ts.T().Skip("TEST_DATABASE_URL not set")
	}
}

// doRequest sends a JSON request with the owner key and returns the recorder.
func (ts *TestSuiteData) doRequest(method, path string, body interface{}) *httptest.ResponseRecorder {
	return ts.doRequestWithKey(method, path, body, "X-OWNER-KEY", testOwnerKey)
}

// jsonRequest builds a JSON request with no auth header.
func (ts *TestSuiteData) jsonRequest(method, path string, body interface{}) *http.Request {
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		ts.Require().NoError(err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	return req
}

// doRequestWithKey sends a JSON request with one auth header, or none when header is empty.
func (ts *TestSuiteData) doRequestWithKey(method, path string, body interface{}, header, key string) *httptest.ResponseRecorder {
	req := ts.jsonRequest(method, path, body)
	if header != "" {
		req.Header.Set(header, key)
	}
	w := httptest.NewRecorder()
	testRouter.ServeHTTP(w, req)
	return w
}

// decode reads a JSON response body into a map.
func (ts *TestSuiteData) decode(w *httptest.ResponseRecorder) map[string]interface{} {
	var body map[string]interface{}
	ts.Require().NoError(json.Unmarshal(w.Body.Bytes(), &body), w.Body.String())
	return body
}

// countRows runs a COUNT query.
func (ts *TestSuiteData) countRows(query string, args ...interface{}) int {
	var n int
	ts.Require().NoError(testPool.QueryRow(context.Background(), query, args...).Scan(&n))
	return n
}

// uniqueName returns a name no other test run uses.
func (ts *TestSuiteData) uniqueName(prefix string) string {
	return fmt.Sprintf("%s %06d", prefix, rand.IntN(1_000_000))
}

// stockOf returns quantity on hand for a SKU.
func (ts *TestSuiteData) stockOf(sku string) map[string]interface{} {
	w := ts.doRequest(http.MethodGet, "/api/v1/inventory/"+sku, nil)
	ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	return ts.decode(w)
}

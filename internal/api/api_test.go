package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
)

func TestError(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		expected *Response
	}{
		{
			name:     "empty input",
			input:    "",
			expected: &Response{Status: statusError, Message: ""},
		},
		{
			name:     "normal case",
			input:    "ERROR MESSAGE",
			expected: &Response{Status: statusError, Message: "error message"},
		},
		{
			name:     "with numbers",
			input:    "ERROR123 MESSAGE",
			expected: &Response{Status: statusError, Message: "error123 message"},
		},
		{
			name:     "with special characters",
			input:    "ERROR!@# MESSAGE",
			expected: &Response{Status: statusError, Message: "error!@# message"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := Error(tc.input)
			assert.Equal(t, tc.expected, actual)
		})
	}
}

func TestCreateRequest(t *testing.T) {
	e := echo.New()

	tests := []struct {
		name       string
		urlParams  string
		wantResult *Request
	}{
		{
			name:       "DefaultValues",
			urlParams:  "?page=&limit=&sort=&order=",
			wantResult: &Request{Page: defaultPage, Limit: defaultLimit, Sort: "", Order: defaultOrder, Search: defaultSearch},
		},
		{
			name:       "PageAndLimit",
			urlParams:  "?page=2&limit=5",
			wantResult: &Request{Page: 2, Limit: 5, Sort: "", Order: defaultOrder, Search: defaultSearch},
		},
		{
			name:       "SortAndOrder",
			urlParams:  "?sort=name&order=asc",
			wantResult: &Request{Page: defaultPage, Limit: defaultLimit, Sort: "name", Order: "asc", Search: defaultSearch},
		},
		{
			name:       "InvalidOrder",
			urlParams:  "?order=invalid",
			wantResult: &Request{Page: defaultPage, Limit: defaultLimit, Sort: "", Order: defaultOrder, Search: defaultSearch},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/"+tt.urlParams, nil)
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)

			gotResult := CreateRequest(c)

			assert.Equal(t, tt.wantResult, gotResult)
		})
	}
}

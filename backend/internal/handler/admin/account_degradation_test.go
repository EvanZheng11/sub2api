//go:build unit

package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type degradationAdminStub struct {
	service.AdminService
	calls []int64
}

func (s *degradationAdminStub) ClearAccountDegradation(_ context.Context, id int64) (*service.Account, error) {
	s.calls = append(s.calls, id)
	if id != 1 {
		return nil, service.ErrAccountNotFound
	}
	return &service.Account{ID: id, Priority: 33, Degraded: false}, nil
}

func TestAccountClearDegradationResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &degradationAdminStub{}
	h := &AccountHandler{adminService: svc}
	router := gin.New()
	router.POST("/admin/accounts/:id/clear-degradation", h.ClearDegradation)
	post := func(id string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/admin/accounts/"+id+"/clear-degradation", nil))
		return w
	}
	require.Equal(t, http.StatusBadRequest, post("0").Code)
	require.Equal(t, http.StatusNotFound, post("2").Code)
	w := post("1")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var body struct {
		Data struct {
			Priority int   `json:"priority"`
			Degraded *bool `json:"degraded"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Equal(t, 33, body.Data.Priority)
	require.NotNil(t, body.Data.Degraded)
	require.False(t, *body.Data.Degraded)
	require.Equal(t, []int64{2, 1}, svc.calls)

	list := dto.AccountListItemFromAccount(dto.AccountFromService(&service.Account{ID: 1, Degraded: true}))
	require.True(t, list.Degraded)
}

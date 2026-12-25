package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/adty404/kredit-plus/internal/auth"
	"github.com/adty404/kredit-plus/internal/domain"
	"github.com/adty404/kredit-plus/internal/usecase"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"gorm.io/gorm"
)

func send(t *testing.T, router http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestRegister_RoleFromBodyIsIgnored(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := new(usecase.MockUserRepository)
	repo.On("FindByEmail", "a@example.com").Return(nil, gorm.ErrRecordNotFound).Once()
	repo.On("Save", mock.MatchedBy(func(u *domain.User) bool { return u.Role == "consumer" })).Return(nil).Once()

	router := gin.New()
	router.POST("/register", NewUserHandler(usecase.NewUserUsecase(repo)).Register)
	rec := send(t, router, http.MethodPost, "/register", "",
		`{"full_name":"A","email":"a@example.com","password":"password123","role":"admin"}`)

	assert.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.NotContains(t, rec.Body.String(), "Password")
	repo.AssertExpectations(t)
}

func TestUpdateConsumer_CreditLimitIsAdminOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("JWT_SECRET", "test-secret")

	const body = `{"full_name":"Budi","overall_credit_limit":999000000}`
	tests := []struct {
		name, role, body string
		wantStatus       int
		wantUpdates      map[string]interface{}
	}{
		{"consumer mengubah plafon", "consumer", body, http.StatusForbidden, nil},
		{"consumer mengubah nama", "consumer", `{"full_name":"Budi"}`, http.StatusOK,
			map[string]interface{}{"full_name": "Budi"}},
		{"admin mengubah plafon", "admin", body, http.StatusOK,
			map[string]interface{}{"full_name": "Budi", "overall_credit_limit": float64(999000000)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			consumer := &domain.Consumer{ID: 7, UserID: 3}
			repo := new(usecase.MockConsumerRepository)
			repo.On("FindByUserID", uint(3)).Return(consumer, nil).Maybe()
			repo.On("FindByID", uint(7)).Return(consumer, nil).Maybe()
			if tt.wantUpdates != nil {
				repo.On("Update", uint(7), tt.wantUpdates).Return(nil).Once()
			}

			handler := NewConsumerHandler(usecase.NewConsumerUsecase(nil, repo, new(usecase.MockUserRepository)))
			router := gin.New()
			router.PUT("/consumers/:id", auth.AuthMiddleware(), handler.UpdateConsumer)
			token, err := auth.GenerateJWT(3, tt.role)
			assert.NoError(t, err)

			rec := send(t, router, http.MethodPut, "/consumers/7", token, tt.body)
			assert.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			repo.AssertExpectations(t)
		})
	}
}

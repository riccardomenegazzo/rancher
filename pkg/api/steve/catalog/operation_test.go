package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rancher/apiserver/pkg/apierror"
	"github.com/rancher/apiserver/pkg/handlers"
	"github.com/rancher/apiserver/pkg/types"
	"github.com/rancher/apiserver/pkg/writer"
	"github.com/rancher/wrangler/v3/pkg/schemas"
	"github.com/rancher/wrangler/v3/pkg/schemas/validation"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

func TestWriteOperationError(t *testing.T) {
	pods := schema.GroupResource{Resource: "pods"}
	forbidden := apierrors.NewForbidden(pods, "helm-operation-example", errors.New("operation pods are refused"))
	conflict := apierrors.NewConflict(pods, "helm-operation-example", errors.New("object has changed"))
	unavailable := apierrors.NewServiceUnavailable("Kubernetes API unavailable")

	tests := []struct {
		name    string
		err     error
		status  int
		code    string
		message string
	}{
		{"admission denial", forbidden, http.StatusForbidden, "Forbidden", forbidden.Error()},
		{"wrapped Kubernetes conflict", fmt.Errorf("create operation: %w", conflict), http.StatusConflict, "Conflict", conflict.Error()},
		{"Kubernetes unavailable", unavailable, http.StatusServiceUnavailable, "ServiceUnavailable", unavailable.Error()},
		{"internal error", errors.New("cannot render operation"), http.StatusInternalServerError, "ServerError", "cannot render operation"},
		{"existing Rancher error", apierror.NewAPIError(validation.InvalidBodyContent, "invalid action"), validation.InvalidBodyContent.Status, validation.InvalidBodyContent.Code, "invalid action"},
		{"missing Kubernetes status code", &apierrors.StatusError{}, http.StatusInternalServerError, "ServerError", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			apiRequest := &types.APIRequest{
				Request:      httptest.NewRequest(http.MethodPost, "/v1/catalog.cattle.io.clusterrepos/example?action=install", nil),
				Response:     response,
				Schema:       &types.APISchema{Schema: &schemas.Schema{ID: "error"}},
				Schemas:      &types.APISchemas{},
				ErrorHandler: handlers.ErrorHandler,
				ResponseWriter: &writer.EncodingResponseWriter{
					ContentType: "application/json",
					Encoder: func(w io.Writer, value any) error {
						return json.NewEncoder(w).Encode(value)
					},
				},
			}

			writeOperationError(apiRequest, tt.err)

			require.Equal(t, tt.status, response.Code)
			var payload struct {
				Status  int    `json:"status"`
				Code    string `json:"code"`
				Message string `json:"message"`
			}
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &payload))
			require.Equal(t, tt.status, payload.Status)
			require.Equal(t, tt.code, payload.Code)
			require.Equal(t, tt.message, payload.Message)
		})
	}
}

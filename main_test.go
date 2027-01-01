package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func TestRoutes(t *testing.T) {
	pod := func(ready corev1.ConditionStatus) *corev1.Pod {
		return &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "pumpkin-0", Namespace: "gcp-pumpkin"},
			Status: corev1.PodStatus{
				Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: ready}},
			},
		}
	}

	tests := []struct {
		name     string
		objs     []runtime.Object
		fail     bool
		wantCode int
		wantBody string
	}{
		{name: "ready pod is up", objs: []runtime.Object{pod(corev1.ConditionTrue)}, wantCode: http.StatusOK, wantBody: "up\n"},
		{name: "not ready pod is down", objs: []runtime.Object{pod(corev1.ConditionFalse)}, wantCode: http.StatusOK, wantBody: "down\n"},
		{name: "missing pod is down", wantCode: http.StatusOK, wantBody: "down\n"},
		{name: "k8s error returns 502", fail: true, wantCode: http.StatusBadGateway, wantBody: "error\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			k8s := fake.NewClientset(tc.objs...)
			if tc.fail {
				k8s.PrependReactor("get", "pods", func(k8stesting.Action) (bool, runtime.Object, error) {
					return true, nil, errors.New("forbidden")
				})
			}

			rec := httptest.NewRecorder()
			routes(k8s).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/status", nil))

			if rec.Code != tc.wantCode || rec.Body.String() != tc.wantBody {
				t.Fatalf("got (%d, %q), want (%d, %q)", rec.Code, rec.Body.String(), tc.wantCode, tc.wantBody)
			}
		})
	}

	t.Run("index serves html", func(t *testing.T) {
		rec := httptest.NewRecorder()
		routes(fake.NewClientset()).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "/v1/status") {
			t.Fatalf("unexpected index response: %d %q", rec.Code, rec.Body.String())
		}
	})
}

package main

import (
	"context"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

const indexHTML = "<!doctype html><p id=s>...</p><script>fetch('/v1/status').then(r=>r.ok?r.text():Promise.reject()).then(t=>s.textContent=t).catch(()=>s.textContent='error')</script>\n"

func routes(k8s kubernetes.Interface) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, indexHTML)
	})
	mux.HandleFunc("GET /v1/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")

		pod, err := k8s.CoreV1().Pods("gcp-pumpkin").Get(r.Context(), "pumpkin-0", metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			_, _ = io.WriteString(w, "down\n")
			return
		}
		if err != nil {
			log.Printf("status check failed: %v", err)
			http.Error(w, "error", http.StatusBadGateway)
			return
		}
		for _, c := range pod.Status.Conditions {
			if c.Type == corev1.PodReady && c.Status == corev1.ConditionTrue {
				_, _ = io.WriteString(w, "up\n")
				return
			}
		}
		_, _ = io.WriteString(w, "down\n")
	})
	return mux
}

func main() {
	endpoint := os.Getenv("CLUSTER_DNS_ENDPOINT")
	if endpoint == "" {
		log.Fatal("CLUSTER_DNS_ENDPOINT is required")
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	ts, err := google.DefaultTokenSource(context.Background(),
		"https://www.googleapis.com/auth/cloud-platform",
		"https://www.googleapis.com/auth/userinfo.email",
	)
	if err != nil {
		log.Fatal(err)
	}
	k8s, err := kubernetes.NewForConfig(&rest.Config{
		Host:    "https://" + endpoint,
		Timeout: 5 * time.Second,
		WrapTransport: func(rt http.RoundTripper) http.RoundTripper {
			return &oauth2.Transport{Source: ts, Base: rt}
		},
	})
	if err != nil {
		log.Fatal(err)
	}

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           routes(k8s),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Fatal(srv.ListenAndServe())
}

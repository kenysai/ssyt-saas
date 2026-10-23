package aiclient

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestListModelsReadsTheGatewayList(t *testing.T) {
	var gotPath, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.Method+" "+r.URL.Path, r.Header.Get("Authorization")
		_, _ = io.WriteString(w, `{"object":"list","data":[{"id":"b-model","supported_endpoint_types":["openai"]},{"id":"a-image","supported_endpoint_types":["image-generation","openai"]},{"id":""},{"id":"c-plain"}]}`)
	}))
	defer srv.Close()

	got, err := newTestClient(srv.URL+"/", time.Second).ListModels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "GET /models" || gotAuth != "Bearer key" {
		t.Errorf("request = %s, auth %q", gotPath, gotAuth)
	}
	if len(got) != 3 || got[0].ID != "b-model" || got[1].ID != "a-image" || got[1].EndpointTypes[0] != "image-generation" || got[2].ID != "c-plain" || got[2].EndpointTypes != nil {
		t.Errorf("models = %+v (an entry without an id is dropped, order is the gateway's)", got)
	}
}

func TestListModelsFailuresAreTyped(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":"secret gateway text"}`)
	}))
	defer bad.Close()
	var se *StatusError
	if _, err := newTestClient(bad.URL, time.Second).ListModels(context.Background()); !errors.As(err, &se) || se.Status != 401 {
		t.Errorf("a 401 is a StatusError, got %v", err)
	}

	junk := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, `<html>`) }))
	defer junk.Close()
	if _, err := newTestClient(junk.URL, time.Second).ListModels(context.Background()); !errors.Is(err, ErrBadResponse) {
		t.Errorf("junk is ErrBadResponse, got %v", err)
	}

	hang := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer hang.Close()
	if _, err := newTestClient(hang.URL, 50*time.Millisecond).ListModels(context.Background()); !errors.Is(err, ErrTimeout) {
		t.Errorf("a hang is ErrTimeout, got %v", err)
	}

	if _, err := New("", "http://x", "m", time.Second, nil).ListModels(context.Background()); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("no key is ErrNotConfigured, got %v", err)
	}
}

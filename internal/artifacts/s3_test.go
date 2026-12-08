package artifacts

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestS3PutReadsTheObjectBack(t *testing.T) {
	var mu sync.Mutex
	objects := map[string][]byte{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" || r.Header.Get("x-amz-content-sha256") == "" {
			t.Errorf("missing signature headers")
		}
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			objects[r.URL.Path] = body
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			body, ok := objects[r.URL.Path]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(body)
		case http.MethodDelete:
			delete(objects, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "unexpected", http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()
	client := &S3{
		Endpoint: server.URL, Bucket: "flow", Region: "us-east-1", Prefix: "artifacts",
		AccessKey: "key", SecretKey: "secret", PathStyle: true, Client: server.Client(),
	}
	payload := bytes.Repeat([]byte("abc"), 1000)
	size, sum, err := client.Put(context.Background(), "object", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	if size != int64(len(payload)) || len(sum) != 64 {
		t.Fatalf("size %d sum %s", size, sum)
	}
	body, err := client.Open(context.Background(), "object")
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	got, _ := io.ReadAll(body)
	if !bytes.Equal(got, payload) {
		t.Fatal("stored bytes differ")
	}
}

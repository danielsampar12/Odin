package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestListModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			t.Fatalf("method = %s, want GET", request.Method)
		}
		if request.URL.Path != "/api/tags" {
			t.Fatalf("path = %s, want /api/tags", request.URL.Path)
		}

		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(map[string]any{
			"models": []map[string]any{
				{
					"name": "qwen2.5-coder:7b",
					"details": map[string]any{
						"parameter_size":     "7B",
						"quantization_level": "Q4_K_M",
					},
				},
				{
					"name": "qwen2.5-coder:14b",
					"details": map[string]any{
						"parameter_size":     "14B",
						"quantization_level": "Q5_K_M",
					},
				},
			},
		})
	}))
	defer server.Close()

	models, err := ListModels(context.Background(), server.URL)
	if err != nil {
		t.Fatalf("ListModels error = %v", err)
	}

	if len(models) != 2 {
		t.Fatalf("len(models) = %d, want 2", len(models))
	}
	if models[0].Name != "qwen2.5-coder:14b" {
		t.Fatalf("models[0].Name = %q, want sorted models", models[0].Name)
	}
}

func TestPullModel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", request.Method)
		}
		if request.URL.Path != "/api/pull" {
			t.Fatalf("path = %s, want /api/pull", request.URL.Path)
		}

		var pullRequest PullRequest
		if err := json.NewDecoder(request.Body).Decode(&pullRequest); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if pullRequest.Model != "qwen2.5-coder:7b" {
			t.Fatalf("model = %q, want qwen2.5-coder:7b", pullRequest.Model)
		}
		if !pullRequest.Stream {
			t.Fatalf("stream = false, want true")
		}

		fmt.Fprint(writer, `{"status":"pulling manifest"}
{"status":"pulling a","digest":"a","total":6000000000,"completed":0}
{"status":"pulling a","digest":"a","total":6000000000,"completed":60000000}
{"status":"pulling a","digest":"a","total":6000000000,"completed":3000000000}
{"status":"pulling a","digest":"a","total":6000000000,"completed":6000000000}
{"status":"pulling b","digest":"b","total":500,"completed":500}
{"status":"success"}
`)
	}))
	defer server.Close()

	var out bytes.Buffer
	response, err := PullModel(context.Background(), server.URL, PullRequest{Model: "qwen2.5-coder:7b"}, &out)
	if err != nil {
		t.Fatalf("PullModel error = %v", err)
	}
	if response.Status != "success" {
		t.Fatalf("status = %q, want success", response.Status)
	}
	if want := "    0% of 6.0 GB\n   50% of 6.0 GB\n  100% of 6.0 GB\n"; out.String() != want {
		t.Fatalf("progress = %q, want %q", out.String(), want)
	}
}

func TestPullModelError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(writer).Encode(map[string]string{
			"error": "model not found",
		})
	}))
	defer server.Close()

	_, err := PullModel(context.Background(), server.URL, PullRequest{Model: "missing-model"}, nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if err.Error() != "model not found" {
		t.Fatalf("error = %q, want %q", err.Error(), "model not found")
	}
}

func TestPullModelFailsMidStream(t *testing.T) {
	for body, want := range map[string]string{
		`{"status":"pulling manifest"}` + "\n" + `{"error":"no space left on device"}`: "no space left on device",
		`{"status":"pulling a","digest":"a","total":6000000000,"completed":1}`:         "run it again to resume",
	} {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			fmt.Fprintln(writer, body)
		}))
		_, err := PullModel(context.Background(), server.URL, PullRequest{Model: "m"}, nil)
		server.Close()
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %v, want %q", err, want)
		}
	}
}

func TestContextModelName(t *testing.T) {
	testCases := map[string]string{
		"qwen3.5:9b-q4_K_M": "qwen3.5:9b-q4_K_M-ctx32k",
		"llama3.1":          "llama3.1:latest-ctx32k",
	}
	for base, want := range testCases {
		if got := ContextModelName(base, 32768); got != want {
			t.Fatalf("ContextModelName(%q) = %q, want %q", base, got, want)
		}
	}
}

func TestCreateContextModel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.URL.Path != "/api/create" {
			t.Fatalf("got %s %s, want POST /api/create", request.Method, request.URL.Path)
		}
		var body struct {
			Model      string         `json:"model"`
			From       string         `json:"from"`
			Parameters map[string]int `json:"parameters"`
			Stream     bool           `json:"stream"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if body.Model != "qwen3.5:9b-q4_K_M-ctx16k" || body.From != "qwen3.5:9b-q4_K_M" || body.Parameters["num_ctx"] != 16384 || body.Stream {
			t.Fatalf("unexpected create request: %+v", body)
		}
		_ = json.NewEncoder(writer).Encode(map[string]string{"status": "success"})
	}))
	defer server.Close()

	if err := CreateContextModel(context.Background(), server.URL, "qwen3.5:9b-q4_K_M", 16384, map[string]any{"top_k": 20}); err != nil {
		t.Fatalf("CreateContextModel error = %v", err)
	}
}

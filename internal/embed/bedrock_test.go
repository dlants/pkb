package embed

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
)

func TestSplitBatchesCapsCohereLimit(t *testing.T) {
	// Bedrock Cohere embed-v4 rejects >96 texts per request; splitBatches must
	// keep every batch within the cap while preserving order and coverage.
	mk := func(n int) []string {
		s := make([]string, n)
		for i := range s {
			s[i] = string(rune('a' + i%26))
		}
		return s
	}
	cases := []struct {
		n, want int // n texts -> want batch count at size 96
	}{
		{0, 0}, {1, 1}, {96, 1}, {97, 2}, {192, 2}, {193, 3}, {1114, 12},
	}
	for _, c := range cases {
		texts := mk(c.n)
		batches := splitBatches(texts, maxCohereBatchTexts)
		if len(batches) != c.want {
			t.Errorf("n=%d: got %d batches, want %d", c.n, len(batches), c.want)
		}
		total := 0
		var flat []string
		for _, b := range batches {
			if len(b) > maxCohereBatchTexts {
				t.Errorf("n=%d: batch of %d exceeds cap %d", c.n, len(b), maxCohereBatchTexts)
			}
			total += len(b)
			flat = append(flat, b...)
		}
		if total != c.n {
			t.Errorf("n=%d: batches cover %d texts, want %d", c.n, total, c.n)
		}
		for i := range texts {
			if flat[i] != texts[i] {
				t.Errorf("n=%d: order not preserved at %d", c.n, i)
				break
			}
		}
	}
}

// newFakeBedrock builds a BedrockCohere whose InvokeModel is a fake that
// records each request and returns dims-length zero vectors, one per input text.
func newFakeBedrock(dims int, recorded *[]cohereRequest) *BedrockCohere {
	return &BedrockCohere{
		invoke: func(_ context.Context, in *bedrockruntime.InvokeModelInput, _ ...func(*bedrockruntime.Options)) (*bedrockruntime.InvokeModelOutput, error) {
			var req cohereRequest
			if err := json.Unmarshal(in.Body, &req); err != nil {
				return nil, err
			}
			*recorded = append(*recorded, req)
			var resp cohereResponse
			for i := range req.Texts {
				v := make([]float32, dims)
				v[0] = float32(i)
				resp.Embeddings.Float = append(resp.Embeddings.Float, v)
			}
			body, err := json.Marshal(resp)
			if err != nil {
				return nil, err
			}
			return &bedrockruntime.InvokeModelOutput{Body: body}, nil
		},
		modelID: "cohere.embed-v4:0",
		name:    "cohere.embed-v4:0@" + strconv.Itoa(dims),
		dims:    dims,
	}
}

func TestEmbedChunksSplitsRequestsAndPreservesOrder(t *testing.T) {
	var reqs []cohereRequest
	b := newFakeBedrock(4, &reqs)

	texts := make([]string, 200)
	for i := range texts {
		texts[i] = strconv.Itoa(i)
	}
	out, err := b.EmbedChunks(texts)
	if err != nil {
		t.Fatal(err)
	}
	if len(reqs) != 3 {
		t.Fatalf("got %d InvokeModel calls, want 3", len(reqs))
	}
	var flat []string
	for _, r := range reqs {
		if len(r.Texts) > maxCohereBatchTexts {
			t.Errorf("batch of %d exceeds cap", len(r.Texts))
		}
		flat = append(flat, r.Texts...)
	}
	for i := range texts {
		if flat[i] != texts[i] {
			t.Fatalf("order not preserved at %d", i)
		}
	}
	if len(out) != len(texts) {
		t.Fatalf("got %d embeddings, want %d", len(out), len(texts))
	}
	// Embeddings must stay aligned with the inputs across the batch boundary.
	if out[96][0] != 0 || out[97][0] != 1 {
		t.Errorf("embeddings misaligned at batch boundary: %v %v", out[96][0], out[97][0])
	}
}

func TestInputTypeAndOutputDimension(t *testing.T) {
	var reqs []cohereRequest
	b := newFakeBedrock(512, &reqs)

	if _, err := b.EmbedChunk("doc"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.EmbedQuery("q"); err != nil {
		t.Fatal(err)
	}
	if reqs[0].InputType != "search_document" {
		t.Errorf("chunk input_type = %q", reqs[0].InputType)
	}
	if reqs[1].InputType != "search_query" {
		t.Errorf("query input_type = %q", reqs[1].InputType)
	}
	for _, r := range reqs {
		if r.OutputDimension != 512 {
			t.Errorf("output_dimension = %d, want 512", r.OutputDimension)
		}
	}
}

func TestBedrockIsNotContextual(t *testing.T) {
	var reqs []cohereRequest
	var m EmbeddingModel = newFakeBedrock(4, &reqs)
	if _, ok := m.(ContextualEmbeddingModel); ok {
		t.Fatal("BedrockCohere must not satisfy ContextualEmbeddingModel")
	}
}

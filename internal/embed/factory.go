package embed

import (
	"context"
	"fmt"
)

// Build constructs an embedding model from a provider/model/dimensions
// selection (as recorded in the repo config). The "voyage" provider returns a
// Voyage AI contextualized model; "bedrock" returns a Cohere-on-Bedrock model;
// "mock" returns a deterministic test model. Only the Voyage model supports
// contextualized whole-document embeddings.
func Build(provider, model string, dims int, region, profile, baseURL, apiKeyEnv string) (EmbeddingModel, error) {
	switch provider {
	case "voyage", "":
		return NewVoyage(baseURL, apiKeyEnv, model, dims)
	case "bedrock":
		return NewBedrockCohere(context.Background(), region, profile, model, dims)
	case "mock":
		return NewMockModel(model, dims), nil
	default:
		return nil, fmt.Errorf("unknown embedding provider %q", provider)
	}
}

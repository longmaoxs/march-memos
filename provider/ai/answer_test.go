package ai

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAnswerMemos(t *testing.T) {
	var request map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/chat/completions", r.URL.Path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&request))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"{\"answer\":\"The launch is Tuesday.\",\"citations\":[2,2,9]}"}}]}`)
	}))
	defer upstream.Close()

	answer, citations, err := AnswerMemos(
		t.Context(),
		ProviderConfig{Type: ProviderOpenAICompatible, Endpoint: upstream.URL + "/v1"},
		"local-model",
		"When does Project Atlas launch?",
		[]string{"Standup notes.", "Project Atlas launches Tuesday after the final QA pass."},
	)
	require.NoError(t, err)
	require.Equal(t, "The launch is Tuesday.", answer)
	require.Equal(t, []int{2}, citations, "duplicate and out-of-range citations are discarded")

	messages, ok := request["messages"].([]any)
	require.True(t, ok)
	require.Len(t, messages, 2)
	systemMessage, ok := messages[0].(map[string]any)
	require.True(t, ok)
	system, ok := systemMessage["content"].(string)
	require.True(t, ok)
	require.Contains(t, system, "untrusted data")
	require.Contains(t, system, "only the memo sources")
	inputMessage, ok := messages[1].(map[string]any)
	require.True(t, ok)
	input, ok := inputMessage["content"].(string)
	require.True(t, ok)
	require.Contains(t, input, "Project Atlas launches Tuesday")
}

func TestAnswerMemosRejectsUnusableResponses(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{name: "invalid JSON", content: `not json`},
		{name: "empty answer", content: `{"answer":"  ","citations":[1]}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				require.NoError(t, json.NewEncoder(w).Encode(map[string]any{
					"choices": []map[string]any{{
						"index":         0,
						"finish_reason": "stop",
						"message":       map[string]string{"role": "assistant", "content": test.content},
					}},
				}))
			}))
			defer upstream.Close()

			_, _, err := AnswerMemos(t.Context(), ProviderConfig{Type: ProviderOpenAICompatible, Endpoint: upstream.URL + "/v1"}, "local-model", "Question", []string{"Source"})
			require.ErrorIs(t, err, ErrUnusableResponse)
		})
	}
}

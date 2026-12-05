package test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/usememos/memos/internal/ratelimit"
	apipb "github.com/usememos/memos/proto/gen/api"
	storepb "github.com/usememos/memos/proto/gen/store"
	"github.com/usememos/memos/store"
)

type fakeAskProvider struct {
	server    *httptest.Server
	chatCalls atomic.Int32
	failChat  atomic.Bool

	mu          sync.Mutex
	lastChatAsk string
	chatModel   string
	embedModel  string
}

func newFakeAskProvider(t *testing.T) *fakeAskProvider {
	f := &fakeAskProvider{}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/embeddings":
			var body struct {
				Input []string `json:"input"`
				Model string   `json:"model"`
			}
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			f.mu.Lock()
			f.embedModel = body.Model
			f.mu.Unlock()
			data := make([]map[string]any, 0, len(body.Input))
			for i, text := range body.Input {
				vector := make([]float64, 26)
				for _, c := range strings.ToLower(text) {
					if c >= 'a' && c <= 'z' {
						vector[c-'a']++
					}
				}
				vector[0] += 0.01
				data = append(data, map[string]any{"object": "embedding", "index": i, "embedding": vector})
			}
			w.Header().Set("Content-Type", "application/json")
			require.NoError(t, json.NewEncoder(w).Encode(map[string]any{"object": "list", "model": "letters", "data": data}))
		case "/v1/chat/completions":
			f.chatCalls.Add(1)
			if f.failChat.Load() {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			var body struct {
				Model    string `json:"model"`
				Messages []struct {
					Role    string `json:"role"`
					Content string `json:"content"`
				} `json:"messages"`
			}
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			if len(body.Messages) > 0 {
				f.mu.Lock()
				f.lastChatAsk = body.Messages[len(body.Messages)-1].Content
				f.chatModel = body.Model
				f.mu.Unlock()
			}
			content := `{"answer":"Project Atlas launches Tuesday after the final QA pass.","citations":[1,1,99]}`
			w.Header().Set("Content-Type", "application/json")
			require.NoError(t, json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{
					"index":         0,
					"finish_reason": "stop",
					"message":       map[string]string{"role": "assistant", "content": content},
				}},
			}))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeAskProvider) lastAsk() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastChatAsk
}

func (f *fakeAskProvider) models() (string, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.embedModel, f.chatModel
}

func enableAskMemos(ctx context.Context, t *testing.T, ts *TestService, endpoint string, text, embedding bool) {
	providers := []*storepb.AIProviderConfig{{
		Id: "local", Title: "Local", Type: storepb.AIProviderType_OPENAI_COMPATIBLE, Endpoint: endpoint + "/v1",
	}}
	setting := &storepb.InstanceAISetting{Providers: providers}
	if text {
		setting.TextGeneration = &storepb.TextGenerationConfig{ProviderId: "local", Model: "answer-model"}
	}
	if embedding {
		setting.Embedding = &storepb.EmbeddingConfig{ProviderId: "local", Model: "letters"}
	}
	_, err := ts.Store.UpsertInstanceSetting(ctx, &storepb.InstanceSetting{
		Key:   storepb.InstanceSettingKey_AI,
		Value: &storepb.InstanceSetting_AiSetting{AiSetting: setting},
	})
	require.NoError(t, err)
}

func enableQwenAskMemos(ctx context.Context, t *testing.T, ts *TestService, endpoint string) {
	setting := &storepb.InstanceAISetting{
		Providers: []*storepb.AIProviderConfig{{
			Id: "qwen", Title: "Qwen", Type: storepb.AIProviderType_QWEN, Endpoint: endpoint + "/v1", ApiKey: "test-key",
		}},
		TextGeneration: &storepb.TextGenerationConfig{ProviderId: "qwen", Model: "qwen-plus"},
		Embedding:      &storepb.EmbeddingConfig{ProviderId: "qwen", Model: "text-embedding-v4"},
	}
	_, err := ts.Store.UpsertInstanceSetting(ctx, &storepb.InstanceSetting{
		Key:   storepb.InstanceSettingKey_AI,
		Value: &storepb.InstanceSetting_AiSetting{AiSetting: setting},
	})
	require.NoError(t, err)
}

func askErrorReason(err error) string {
	for _, detail := range status.Convert(err).Details() {
		if info, ok := detail.(*errdetails.ErrorInfo); ok {
			return info.Reason
		}
	}
	return ""
}

func TestAskMemos(t *testing.T) {
	ctx := context.Background()
	ts := NewTestService(t)
	defer ts.Cleanup()
	provider := newFakeAskProvider(t)

	admin, err := ts.CreateHostUser(ctx, "admin")
	require.NoError(t, err)
	adminCtx := ts.CreateUserContext(ctx, admin.ID)
	alice, err := ts.CreateRegularUser(ctx, "alice")
	require.NoError(t, err)
	aliceCtx := ts.CreateUserContext(ctx, alice.ID)
	bob, err := ts.CreateRegularUser(ctx, "bob")
	require.NoError(t, err)
	bobCtx := ts.CreateUserContext(ctx, bob.ID)

	enableAskMemos(ctx, t, ts, provider.server.URL, false, true)
	create := func(ctx context.Context, content string, visibility apipb.Visibility) *apipb.Memo {
		memo, err := ts.Service.CreateMemo(ctx, &apipb.CreateMemoRequest{Memo: &apipb.Memo{Content: content, Visibility: visibility}})
		require.NoError(t, err)
		return memo
	}
	atlas := create(aliceCtx, "Project Atlas launches Tuesday after the final QA pass.", apipb.Visibility_PRIVATE)
	create(bobCtx, "Bob's private Project Atlas launch secret is Saturday.", apipb.Visibility_PRIVATE)
	runIndexer(adminCtx, t, ts)

	ask := func(ctx context.Context, question, filter string) (*apipb.AskMemosResponse, error) {
		return ts.Service.AskMemos(ctx, &apipb.AskMemosRequest{Question: question, Filter: filter})
	}

	t.Run("requires both text generation and embeddings", func(t *testing.T) {
		_, err := ask(aliceCtx, "When does Project Atlas launch?", "")
		require.Equal(t, codes.FailedPrecondition, status.Code(err))
		enableAskMemos(ctx, t, ts, provider.server.URL, true, false)
		_, err = ask(aliceCtx, "When does Project Atlas launch?", "")
		require.Equal(t, codes.FailedPrecondition, status.Code(err))
		enableAskMemos(ctx, t, ts, provider.server.URL, true, true)
	})

	t.Run("answers from readable memos and keeps private memos out", func(t *testing.T) {
		atlasUID := strings.TrimPrefix(atlas.Name, "memos/")
		before, err := ts.Store.GetMemo(ctx, &store.FindMemo{UID: &atlasUID})
		require.NoError(t, err)
		resp, err := ask(aliceCtx, "When does Project Atlas launch?", "")
		require.NoError(t, err)
		require.Equal(t, "Project Atlas launches Tuesday after the final QA pass.", resp.Answer)
		require.Len(t, resp.Sources, 1, "duplicate and out-of-range citations are discarded")
		require.Equal(t, atlas.Name, resp.Sources[0].Memo)
		require.Equal(t, "Project Atlas launches Tuesday after the final QA pass.", resp.Sources[0].Excerpt)
		require.Contains(t, provider.lastAsk(), "Project Atlas launches Tuesday")
		require.NotContains(t, provider.lastAsk(), "Bob's private")
		after, err := ts.Store.GetMemo(ctx, &store.FindMemo{UID: &atlasUID})
		require.NoError(t, err)
		require.Equal(t, before.Content, after.Content)
		require.Equal(t, before.Visibility, after.Visibility)
		require.Equal(t, before.RowStatus, after.RowStatus)
		t.Logf("Question: When does Project Atlas launch?")
		t.Logf("Answer: %s", resp.Answer)
		t.Logf("Source: %s", resp.Sources[0].Excerpt)
	})

	t.Run("returns a fixed answer without calling the text model when nothing matches", func(t *testing.T) {
		callsBefore := provider.chatCalls.Load()
		resp, err := ask(aliceCtx, "What is the budget for Project Atlas?", `visibility == "PUBLIC"`)
		require.NoError(t, err)
		require.Equal(t, "I could not find enough information in your memos to answer that.", resp.Answer)
		require.Empty(t, resp.Sources)
		require.Equal(t, callsBefore, provider.chatCalls.Load())
		t.Logf("Question: What is the budget for Project Atlas?")
		t.Logf("Answer: %s", resp.Answer)
	})

	t.Run("reports provider failures and validates the question", func(t *testing.T) {
		provider.failChat.Store(true)
		_, err := ask(aliceCtx, "When does Project Atlas launch?", "")
		provider.failChat.Store(false)
		require.Equal(t, codes.Unavailable, status.Code(err))
		require.Equal(t, "AI_PROVIDER_ERROR", askErrorReason(err))

		_, err = ask(ctx, "When does Project Atlas launch?", "")
		require.Equal(t, codes.Unauthenticated, status.Code(err))
		_, err = ask(aliceCtx, "  ", "")
		require.Equal(t, codes.InvalidArgument, status.Code(err))
		_, err = ask(aliceCtx, strings.Repeat("字", 1025), "")
		require.Equal(t, codes.InvalidArgument, status.Code(err))
	})

	t.Run("gates the instance profile on both capabilities", func(t *testing.T) {
		profile, err := ts.Service.GetInstanceProfile(aliceCtx, &apipb.GetInstanceProfileRequest{})
		require.NoError(t, err)
		require.True(t, profile.GetAiFeatures().GetAskMemos())
		enableAskMemos(ctx, t, ts, provider.server.URL, false, true)
		profile, err = ts.Service.GetInstanceProfile(aliceCtx, &apipb.GetInstanceProfileRequest{})
		require.NoError(t, err)
		require.False(t, profile.GetAiFeatures().GetAskMemos())
		enableAskMemos(ctx, t, ts, provider.server.URL, true, true)
	})

	t.Run("charges only questions that reach the text model", func(t *testing.T) {
		limiter := ratelimit.NewMemoryLimiter(ratelimit.Policy{
			ratelimit.ScopeSemanticSearchUser: {Limit: 100, Window: time.Hour},
			ratelimit.ScopeAskMemosUser:       {Limit: 1, Window: time.Hour},
		})
		ts.Service.RateLimiter = limiter
		defer func() { ts.Service.RateLimiter = nil }()
		key := strconv.Itoa(int(alice.ID))
		require.Equal(t, 1, limiter.Allowed(ratelimit.ScopeAskMemosUser, key, 1).Remaining)

		_, err := ask(aliceCtx, "What is the budget for Project Atlas?", `visibility == "PUBLIC"`)
		require.NoError(t, err)
		require.Equal(t, 1, limiter.Allowed(ratelimit.ScopeAskMemosUser, key, 1).Remaining, "a request with no sources costs no Ask budget")

		_, err = ask(aliceCtx, "When does Project Atlas launch?", "")
		require.NoError(t, err)
		require.Equal(t, 0, limiter.Allowed(ratelimit.ScopeAskMemosUser, key, 1).Remaining)

		callsBefore := provider.chatCalls.Load()
		_, err = ask(aliceCtx, "When does Project Atlas launch?", "")
		require.Equal(t, codes.ResourceExhausted, status.Code(err))
		require.Equal(t, callsBefore, provider.chatCalls.Load())
	})
}

func TestAskMemosWithQwen(t *testing.T) {
	ctx := context.Background()
	ts := NewTestService(t)
	defer ts.Cleanup()
	provider := newFakeAskProvider(t)
	enableQwenAskMemos(ctx, t, ts, provider.server.URL)

	admin, err := ts.CreateHostUser(ctx, "admin")
	require.NoError(t, err)
	adminCtx := ts.CreateUserContext(ctx, admin.ID)
	alice, err := ts.CreateRegularUser(ctx, "alice")
	require.NoError(t, err)
	aliceCtx := ts.CreateUserContext(ctx, alice.ID)

	_, err = ts.Service.CreateMemo(aliceCtx, &apipb.CreateMemoRequest{Memo: &apipb.Memo{
		Content:    "Project Atlas launches Tuesday after the final QA pass.",
		Visibility: apipb.Visibility_PRIVATE,
	}})
	require.NoError(t, err)
	runIndexer(adminCtx, t, ts)

	resp, err := ts.Service.AskMemos(aliceCtx, &apipb.AskMemosRequest{Question: "When does Project Atlas launch?"})
	require.NoError(t, err)
	require.Equal(t, "Project Atlas launches Tuesday after the final QA pass.", resp.Answer)
	require.Len(t, resp.Sources, 1)
	embeddingModel, chatModel := provider.models()
	require.Equal(t, "text-embedding-v4", embeddingModel)
	require.Equal(t, "qwen-plus", chatModel)
	t.Logf("Question: When does Project Atlas launch?")
	t.Logf("Embedding model: %s", embeddingModel)
	t.Logf("Answer model: %s", chatModel)
	t.Logf("Answer: %s", resp.Answer)
	t.Logf("Source: %s", resp.Sources[0].Excerpt)
}

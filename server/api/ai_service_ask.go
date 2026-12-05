package api

import (
	"context"
	"strings"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/usememos/memos/core/memoembedding"
	"github.com/usememos/memos/internal/ratelimit"
	apipb "github.com/usememos/memos/proto/gen/api"
	"github.com/usememos/memos/provider/ai"
)

const (
	maxAskMemosQuestionLength = 1024
	maxAskMemosSources        = 8
	maxAskMemosSourceRunes    = 4000
	maxAskMemosPromptRunes    = 16000
	maxAskMemosExcerptRunes   = 320

	askMemosNoSourcesAnswer = "I could not find enough information in your memos to answer that."
)

// AskMemos answers a question from memos the caller can read. It is read-only:
// the model receives text and returns text, and no memo is changed here.
func (s *APIService) AskMemos(ctx context.Context, request *apipb.AskMemosRequest) (*apipb.AskMemosResponse, error) {
	user, err := s.fetchCurrentUser(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get current user")
	}
	if user == nil {
		return nil, status.Errorf(codes.Unauthenticated, "user not authenticated")
	}
	question := strings.TrimSpace(request.GetQuestion())
	if question == "" || utf8.RuneCountInString(question) > maxAskMemosQuestionLength {
		return nil, status.Errorf(codes.InvalidArgument, "provide a question of 1 to %d characters", maxAskMemosQuestionLength)
	}

	setting, err := s.Store.GetInstanceAISetting(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get AI settings")
	}
	textConfig := setting.GetTextGeneration()
	if textConfig.GetProviderId() == "" || textConfig.GetModel() == "" {
		return nil, status.Errorf(codes.FailedPrecondition, "text generation is not configured")
	}
	if _, ok := memoembedding.ConfigFromSetting(setting); !ok || s.MemoEmbedding == nil {
		return nil, status.Errorf(codes.FailedPrecondition, "semantic search is not configured")
	}
	provider, err := s.resolveAIProvider(setting, textConfig.GetProviderId())
	if err != nil {
		return nil, err
	}

	search, err := s.SemanticSearchMemos(ctx, &apipb.SemanticSearchMemosRequest{
		Query:    question,
		PageSize: maxAskMemosSources,
		Filter:   request.GetFilter(),
	})
	if err != nil {
		return nil, err
	}
	sources := askMemosSources(search.GetMemos())
	if len(sources) == 0 {
		return &apipb.AskMemosResponse{Answer: askMemosNoSourcesAnswer, Sources: []*apipb.AskMemosSource{}}, nil
	}
	promptSources := make([]string, 0, len(sources))
	for _, source := range sources {
		promptSources = append(promptSources, source.prompt)
	}

	// Charged last, so only a question that reaches the text model spends the budget.
	if err := s.throttleAndCharge(ratelimit.ScopeAskMemosUser, userKey(user.ID), 1); err != nil {
		return nil, err
	}
	answer, citations, err := ai.AnswerMemos(ctx, provider, textConfig.GetModel(), question, promptSources)
	if err != nil {
		if ctx.Err() != nil {
			return nil, status.FromContextError(ctx.Err()).Err()
		}
		failure := ai.ClassifyFailure(err)
		logAIFailure("ask_memos", provider, textConfig.GetModel(), failure)
		return nil, newAIFailureError("failed to answer from memos: ", provider, failure)
	}
	response := &apipb.AskMemosResponse{Answer: answer, Sources: []*apipb.AskMemosSource{}}
	for _, citation := range citations {
		source := sources[citation-1]
		response.Sources = append(response.Sources, &apipb.AskMemosSource{Memo: source.name, Excerpt: source.excerpt})
	}
	return response, nil
}

type askMemosSource struct {
	name    string
	excerpt string
	prompt  string
}

func askMemosSources(memos []*apipb.Memo) []askMemosSource {
	sources := make([]askMemosSource, 0, min(len(memos), maxAskMemosSources))
	totalRunes := 0
	for _, memo := range memos {
		content := strings.TrimSpace(memo.GetContent())
		if content == "" {
			continue
		}
		prompt := truncateRunes(content, maxAskMemosSourceRunes)
		length := utf8.RuneCountInString(prompt)
		if totalRunes+length > maxAskMemosPromptRunes {
			break
		}
		sources = append(sources, askMemosSource{
			name:    memo.GetName(),
			excerpt: excerptRunes(content, maxAskMemosExcerptRunes),
			prompt:  prompt,
		})
		totalRunes += length
	}
	return sources
}

func excerptRunes(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	return truncateRunes(text, limit)
}

func truncateRunes(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	runes := []rune(text)
	if limit <= 3 {
		return string(runes[:limit])
	}
	return string(runes[:limit-3]) + "..."
}

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	rpc "github.com/Tangerg/flame/plugins/github/internal/contract"
	"github.com/Tangerg/flame/plugins/github/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// issueFixtureMode makes the test binary the installed backend of a Runtime
// test, which passes the GitHub endpoint and Git origin as arguments.
const issueFixtureMode = "issue-fixture"

func TestMain(tests *testing.M) {
	if len(os.Args) == 4 && os.Args[1] == issueFixtureMode {
		endpoint, origin := os.Args[2], os.Args[3]
		backend.Main("github", func(ctx context.Context, data string) error {
			address, err := url.Parse(endpoint)
			if err != nil {
				return err
			}
			transport := roundTrip(func(request *http.Request) (*http.Response, error) {
				request = request.Clone(request.Context())
				request.URL.Scheme, request.URL.Host = address.Scheme, address.Host
				return http.DefaultTransport.RoundTrip(request)
			})
			return serveGitHub(ctx, data, transport, origin)
		})
		os.Exit(0)
	}
	os.Exit(tests.Run())
}

type githubBackend struct {
	connector *connector
	exports   map[string]frame.Service
	stop      func()
}

// openGitHub prepares the production unit in this process. A Git origin also
// follows reviews the way the installed backend does, announcing each
// committed change through notify instead of Runtime.
func openGitHub(t *testing.T, database string, transport http.RoundTripper, token *string, gitOrigin string, notify func(context.Context) error) *githubBackend {
	t.Helper()
	store, err := openStore(t.Context(), database)
	if err != nil {
		t.Fatal(err)
	}
	credential, err := newCredential(token)
	if err != nil {
		t.Fatal(err)
	}
	c, err := newConnector(store, transport, credential)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.configureReview(); err != nil {
		t.Fatal(err)
	}
	unit, err := newUnit(c)
	if err != nil {
		t.Fatal(err)
	}
	lifetime := frame.NewLifetime(t.Context())
	var once sync.Once
	stop := func() {
		once.Do(func() {
			_, closeErr := lifetime.Close(context.Background())
			if err := errors.Join(closeErr, store.db.Close()); err != nil {
				t.Error(err)
			}
		})
	}
	t.Cleanup(stop)
	prepared, err := unit.Open(t.Context(), backend.Setup{Lifetime: lifetime})
	if err != nil {
		t.Fatal(err)
	}
	if err := prepared.Activate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if gitOrigin != "" {
		c.reviewGit.origin = gitOrigin
		interval := 25 * time.Millisecond
		if c.webhook.port != 0 {
			interval = time.Hour
		}
		contracts, err := rpc.NewContracts()
		if err != nil {
			t.Fatal(err)
		}
		pass := func(ctx context.Context) (context.Context, error) { return ctx, nil }
		ctx := lifetime.Context()
		closeWebhook, err := c.startReviewWebhook(ctx, nil, pass, contracts.PublishIssueDelivery.Method())
		if err != nil {
			t.Fatal(err)
		}
		if err := lifetime.Go(ctx, func(ctx context.Context) {
			c.followReviews(ctx, interval, nil, pass, notify)
			if closeWebhook != nil {
				if err := closeWebhook(); err != nil {
					t.Error(err)
				}
			}
		}); err != nil {
			t.Fatal(err)
		}
	}
	return &githubBackend{connector: c, exports: prepared.Exports, stop: stop}
}

func reviewBackend(t *testing.T, address, database, gitOrigin string) *githubBackend {
	t.Helper()
	upstream, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	token := "local-review-fixture"
	transport := roundTrip(func(request *http.Request) (*http.Response, error) {
		testRequest := request.Clone(request.Context())
		testRequest.URL.Scheme, testRequest.URL.Host = upstream.Scheme, upstream.Host
		return http.DefaultTransport.RoundTrip(testRequest)
	})
	return openGitHub(t, database, transport, &token, gitOrigin, func(ctx context.Context) error {
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, address+"/review-notice", nil)
		if err != nil {
			return err
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			return err
		}
		return response.Body.Close()
	})
}

type reviewFixtureSource struct {
	base        string
	heads       [3]string
	headIndex   atomic.Int32
	reviewCount atomic.Int32
	checkReads  atomic.Int32
	polled      chan int
}

func (s *reviewFixtureSource) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	current := s.headIndex.Load()
	head, before, after := s.heads[current], s.heads[0], s.heads[1]
	w.Header().Set("Content-Type", "application/json")
	switch request.URL.Path {
	case "/repos/owner/repo/pulls/42", "/repos/owner/repo/pulls/43":
		number := 42
		if strings.HasSuffix(request.URL.Path, "/43") {
			number, head = 43, s.heads[2]
		}
		fmt.Fprintf(w, `{"number":%d,"title":"Review %d","html_url":"https://github.com/owner/repo/pull/%d","state":"open","draft":false,"head":{"ref":"topic","sha":%q,"repo":{"full_name":"owner/repo"}},"base":{"ref":"main","sha":%q,"repo":{"full_name":"owner/repo"}},"updated_at":"2026-11-20T00:00:00Z","additions":1,"deletions":0,"changed_files":1}`, number, number, number, head, s.base)
		select {
		case s.polled <- number:
		default:
		}
	case "/repos/owner/repo/commits/" + before + "/check-runs":
		if current > 0 {
			fmt.Fprintf(w, `{"total_count":1,"check_runs":[%s]}`, reviewCheckJSON(10, before, "completed", "success"))
		} else {
			fmt.Fprint(w, `{"total_count":0,"check_runs":[]}`)
		}
	case "/repos/owner/repo/commits/" + after + "/check-runs":
		s.checkReads.Add(1)
		fmt.Fprintf(w, `{"total_count":2,"check_runs":[%s,%s]}`,
			reviewCheckJSON(10, before, "completed", "success"), reviewCheckJSON(11, after, "in_progress", ""))
	case "/repos/owner/repo/commits/" + s.heads[2] + "/check-runs":
		fmt.Fprint(w, `{"total_count":0,"check_runs":[]}`)
	case "/repos/owner/repo/issues/42/comments":
		if current > 0 {
			fmt.Fprint(w, `[{"id":30,"html_url":"https://github.com/owner/repo/pull/42#issuecomment-30","body":"Please recheck on the new commit.","user":{"login":"reviewer"},"created_at":"2026-11-20T00:00:00Z","updated_at":"2026-11-20T00:00:00Z"}]`)
		} else {
			fmt.Fprint(w, `[]`)
		}
	case "/repos/owner/repo/issues/43/comments":
		fmt.Fprint(w, `[]`)
	case "/repos/owner/repo/pulls/42/reviews":
		if request.Method != "POST" {
			http.Error(w, "expected review POST", http.StatusMethodNotAllowed)
			return
		}
		s.reviewCount.Add(1)
		var body struct {
			Commit string `json:"commit_id"`
		}
		if json.NewDecoder(request.Body).Decode(&body) != nil || (body.Commit != after && body.Commit != s.heads[2]) {
			http.Error(w, "expected exact reviewed SHA", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"id":40,"html_url":"https://github.com/owner/repo/pull/42#pullrequestreview-40","body":"Checked this revision.","state":"COMMENTED","commit_id":%q,"submitted_at":"2026-11-20T00:00:00Z"}`, body.Commit)
	default:
		http.NotFound(w, request)
	}
}

func reviewCheckJSON(id int, head, status, conclusion string) string {
	verdict := "null"
	if conclusion != "" {
		verdict = fmt.Sprintf("%q", conclusion)
	}
	return fmt.Sprintf(`{"id":%d,"head_sha":%q,"name":"CI","status":%q,"conclusion":%s,"output":{"annotations_count":0}}`, id, head, status, verdict)
}

func reviewRequest[P, R any](t *testing.T, b *githubBackend, method frame.TypedMethod[P, R], key string, request P) R {
	t.Helper()
	result, err := reviewResult(t, b, method, key, request)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// reviewResult issues command "review-"+key, or queries when method is a query.
func reviewResult[P, R any](t *testing.T, b *githubBackend, method frame.TypedMethod[P, R], key string, request P) (R, error) {
	t.Helper()
	ctx, err := framecall.WithInvocation(t.Context(), framecall.Invocation{ID: "review-" + key, Origin: extension.Human, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: "github-owner"}})
	if err != nil {
		t.Fatal(err)
	}
	if method.Method().Kind() == frame.Command {
		return method.Command(ctx, b.exports[contribution], "review-"+key, request)
	}
	return method.Query(ctx, b.exports[contribution], request)
}

func githubReceipt[P, R any](t *testing.T, b *githubBackend, method frame.TypedMethod[P, R], id string, input P) (R, bool) {
	t.Helper()
	var zero R
	admitted, err := framevalue.EncodeJSON(input)
	if err != nil {
		t.Fatal(err)
	}
	read, err := pluginsdk.ReceiptMethod()
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := read.Query(t.Context(), b.exports[backend.ReceiptsExport], pluginsdk.ReceiptRequest{ID: pluginsdk.CommandID(id), Method: method.Method().Name(), InputDigest: admitted.Digest()})
	if err != nil {
		t.Fatal(err)
	}
	if !receipt.Found {
		return zero, false
	}
	value, err := pluginsdk.DecodeReply[R](receipt.Reply)
	if err != nil {
		t.Fatal(err)
	}
	return value, true
}

func TestReviewWorkKeepsCommitEvidenceAndDiscussionAcrossRestart(t *testing.T) {
	source := &reviewFixtureSource{
		base:  strings.Repeat("1", 40),
		heads: [3]string{strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)},
	}
	server := httptest.NewServer(source)
	t.Cleanup(server.Close)
	database := filepath.Join(t.TempDir(), "github.db")
	owner := reviewBackend(t, server.URL, database, "")
	contracts, err := rpc.NewContracts()
	if err != nil {
		t.Fatal(err)
	}
	first := wire.ReviewWorkInput{IssueInput: wire.IssueInput{Repository: "owner/repo", Number: 42}}
	second := wire.ReviewWorkInput{IssueInput: wire.IssueInput{Repository: "owner/repo", Number: 43}}
	observe := func(input wire.ReviewWorkInput, version int64, key string) wire.ReviewWork {
		return reviewRequest(t, owner, contracts.UpdateReviewWork, key, wire.ReviewWorkChange{ReviewWorkInput: input, ExpectedVersion: version})
	}
	work := observe(first, 0, "inspect-a")
	initial := work.Latest
	secondWork := observe(second, 0, "inspect-other")
	if work.Latest == secondWork.Latest || secondWork.Number != second.Number {
		t.Fatal("two pull requests shared a review")
	}
	first.Revision = initial
	for index, disposition := range []wire.FindingDisposition{wire.FindingAccepted, wire.FindingDeferred} {
		key := fmt.Sprintf("finding-%d", index)
		work = reviewRequest(t, owner, contracts.UpdateReviewWork, key, wire.ReviewWorkChange{
			ReviewWorkInput: first, ExpectedVersion: work.Version,
			Finding: &wire.ReviewFindingInput{Path: "main.go", Side: wire.Right, Line: int64(index + 1), Summary: key},
		})
		work = reviewRequest(t, owner, contracts.UpdateReviewWork, key+"-decision", wire.ReviewWorkChange{
			ReviewWorkInput: first, ExpectedVersion: work.Version,
			Decision: &wire.FindingDecisionInput{Finding: work.Findings[index].ID, Disposition: disposition, Reason: "Inspected on revision A"},
		})
	}
	source.headIndex.Store(1)
	latest := first
	latest.Revision = ""
	work = observe(latest, work.Version, "inspect-b")
	if work.Latest == initial || len(work.NeedsRecheck) != 2 || len(work.Findings) != 0 ||
		len(work.Checks) != 1 || work.Checks[0].HeadSHA != work.Selected.HeadSHA ||
		work.Checks[0].Conclusion != nil || !work.ChecksPartial || len(work.Discussion) != 1 {
		t.Fatalf("new revision mixed evidence or decisions: %+v", work)
	}
	history := observe(first, work.Version, "late-ci")
	if history.Latest != work.Latest || history.Selected.ID != initial || len(history.Checks) != 1 ||
		history.Checks[0].HeadSHA != history.Selected.HeadSHA ||
		history.Findings[0].Decisions[0].Disposition != wire.FindingAccepted ||
		history.Findings[1].Decisions[0].Disposition != wire.FindingDeferred {
		t.Fatalf("late CI changed head or erased original decisions: %+v", history)
	}
	work = observe(latest, history.Version, "duplicate-comment")
	if len(work.Discussion) != 1 || work.Discussion[0].ReceivedAtRevision != work.Latest {
		t.Fatalf("unexpected discussion deliveries: %+v", work.Discussion)
	}
	publication := wire.SubmitReviewInput{
		IssueInput: latest.IssueInput, CommitID: wire.CommitSHA(work.Selected.HeadSHA),
		Event: wire.CommentReview, Body: new("Checked this revision."),
	}
	if review := reviewRequest(t, owner, contracts.SubmitReview, "publish", publication); review.ID != 40 {
		t.Fatalf("wrong publication acknowledgement: %+v", review)
	}
	owner.stop()
	owner = reviewBackend(t, server.URL, database, "")
	receipt, found := githubReceipt(t, owner, contracts.SubmitReview, "review-publish", publication)
	if !found || receipt.ID != 40 || source.reviewCount.Load() != 1 {
		t.Fatalf("original publication was not recovered: found=%v calls=%d receipt=%+v", found, source.reviewCount.Load(), receipt)
	}
	reopened := reviewRequest(t, owner, contracts.ReviewWork, "read-original", first)
	other := reviewRequest(t, owner, contracts.ReviewWork, "read-other", second)
	if reopened.Selected.ID != initial || len(reopened.Findings) != 2 ||
		other.Version != secondWork.Version || len(other.Findings) != 0 || len(other.Discussion) != 0 {
		t.Fatalf("restart lost history or crossed pull requests: review=%+v other=%+v", reopened, other)
	}
}

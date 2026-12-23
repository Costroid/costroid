package scm_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/scm"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

const azurePull = scmtest.AzurePullRequest

func azureAdapter(t *testing.T, stub *scmtest.Azure) *scm.Azure {
	t.Helper()
	host, err := scm.NewAzure(scm.AzureOptions{
		Collection: stub.Collection(), Project: stub.Project(), Repository: stub.Repository(),
		Client: &http.Client{}, Tokens: scm.StaticToken(stub.Token),
	})
	if err != nil {
		t.Fatal(err)
	}
	return host
}

// TestOneThreadIsKeptAndItsStateFollowsTheVerdict posts on one pull request
// across pushes, with what a person does to the thread between them.
func TestOneThreadIsKeptAndItsStateFollowsTheVerdict(t *testing.T) {
	for name, c := range map[string]struct {
		found scmtest.Thread
		act   bool
		want  string
		// second says a new thread is started beside the one found.
		second bool
	}{
		"nothing to do":                          {scmtest.Thread{Status: "closed"}, false, "closed", false},
		"a rule breaks":                          {scmtest.Thread{Status: "closed"}, true, "active", false},
		"it is mended":                           {scmtest.Thread{Status: "active"}, false, "closed", false},
		"it is mended while pending":             {scmtest.Thread{Status: "pending"}, false, "closed", false},
		"a person resolved it, and it breaks":    {scmtest.Thread{Status: "fixed"}, true, "active", false},
		"a person resolved it, and it is mended": {scmtest.Thread{Status: "wontFix"}, false, "wontFix", false},
		"a person deleted the comment":           {scmtest.Thread{Status: "active", CommentDeleted: true}, true, "active", true},
		"a person deleted the thread":            {scmtest.Thread{Status: "active", Deleted: true}, false, "closed", true},
		"another account wrote it":               {scmtest.Thread{Status: "active", AuthorID: "another"}, true, "active", true},
		"the host wrote it":                      {scmtest.Thread{Type: "system"}, false, "closed", true},
	} {
		t.Run(name, func(t *testing.T) {
			stub := scmtest.NewAzure(t)
			found := c.found
			found.ID, found.Body = 7, marker+" old"
			if found.AuthorID == "" {
				found.AuthorID = stub.UserID
			}
			stub.Threads = []scmtest.Thread{{ID: 3, Status: "active", Body: "chatter", AuthorID: "another"}, found}
			if err := azureAdapter(t, stub).UpsertThread(context.Background(), azurePull, marker, marker+" new", c.act); err != nil {
				t.Fatal(err)
			}
			if posted := len(stub.Threads) == 3; posted != c.second {
				t.Fatalf("threads = %+v", stub.Threads)
			}
			if last := stub.Threads[len(stub.Threads)-1]; last.Body != marker+" new" || last.Status != c.want {
				t.Errorf("the thread is %+v, want it %s", last, c.want)
			}
			if c.second && stub.Threads[1] != found {
				t.Errorf("the thread found was changed: %+v", stub.Threads[1])
			}
			if stub.Threads[0].Body != "chatter" {
				t.Errorf("another thread was changed: %+v", stub.Threads[0])
			}
		})
	}
}

// TestASecondReportEditsTheFirstOnesThread posts twice from nothing.
func TestASecondReportEditsTheFirstOnesThread(t *testing.T) {
	stub := scmtest.NewAzure(t)
	host := azureAdapter(t, stub)
	for _, body := range []string{marker + " first", marker + " second"} {
		if err := host.UpsertComment(context.Background(), azurePull, marker, body); err != nil {
			t.Fatal(err)
		}
	}
	if len(stub.Threads) != 1 || stub.Threads[0].Body != marker+" second" || stub.Threads[0].Status != "closed" {
		t.Errorf("threads = %+v", stub.Threads)
	}
	if writes := stub.Writes(); len(writes) != 2 || !strings.HasPrefix(writes[0], "POST") || !strings.HasPrefix(writes[1], "PATCH") {
		t.Errorf("writes = %v", writes)
	}
	if found, err := host.HasComment(context.Background(), azurePull, marker); err != nil || !found {
		t.Errorf("HasComment = %t, %v", found, err)
	}
}

// TestAFailedSearchOrEditStartsNoSecondThread holds a refusal that says
// nothing of who wrote the thread to posting nothing.
func TestAFailedSearchOrEditStartsNoSecondThread(t *testing.T) {
	for _, failure := range []string{"GET /threads", "PATCH /comments/"} {
		stub := scmtest.NewAzure(t)
		stub.Threads = []scmtest.Thread{{ID: 7, Status: "closed", Body: marker, AuthorID: stub.UserID}}
		stub.Fail[failure] = http.StatusBadGateway
		err := azureAdapter(t, stub).UpsertComment(context.Background(), azurePull, marker, marker+" new")
		if err == nil || len(stub.Threads) != 1 {
			t.Errorf("%s: err = %v, threads = %+v", failure, err, stub.Threads)
		}
	}
}

func TestAzureReadsThePullRequestItsBranchAndItsFiles(t *testing.T) {
	ctx := context.Background()
	stub := scmtest.NewAzure(t)
	stub.Target, stub.TargetSHA = "release/1", sampleSHA
	stub.Branches = map[string]string{"release/1": movedSHA, "release/10": sampleSHA, "release/1/fix": sampleSHA}
	stub.Files[movedSHA] = map[string]string{"costroid.yml": "comment:\n  show_cost: true\n"}
	host := azureAdapter(t, stub)
	pull, err := host.Pull(ctx, azurePull)
	if err != nil || pull != (scm.AzurePull{TargetBranch: "release/1", TargetSHA: sampleSHA, Open: true, SourceBranch: "change"}) {
		t.Fatalf("pull = %+v, %v", pull, err)
	}
	head, err := host.BranchHead(ctx, pull.TargetBranch)
	if err != nil || head != movedSHA {
		t.Fatalf("head = %s, %v", head, err)
	}
	if data, err := host.ReadFile(ctx, "costroid.yml", head); err != nil || string(data) != stub.Files[movedSHA]["costroid.yml"] {
		t.Errorf("data = %q, %v", data, err)
	}
	if _, err := host.ReadFile(ctx, "costroid.yml", sampleSHA); !errors.Is(err, scm.ErrNotFound) {
		t.Errorf("err = %v", err)
	}
	if _, err := host.ReadFile(ctx, "costroid.yml", "main"); err == nil {
		t.Error("a file was read at a branch, which moves")
	}
	if _, err := host.BranchHead(ctx, "release"); err == nil {
		t.Error("a branch that is not there has a head")
	}
	stub.Fork = true
	if pull, err := host.Pull(ctx, azurePull); err != nil || !pull.Fork {
		t.Errorf("a fork's pull request = %+v, %v", pull, err)
	}
}

func TestAzureVisibilityIsTheProjects(t *testing.T) {
	for stated, want := range map[string]scm.Visibility{"public": scm.Public, "private": scm.Private} {
		stub := scmtest.NewAzure(t)
		stub.Visibility = stated
		if got, err := azureAdapter(t, stub).Visibility(context.Background()); err != nil || got != want {
			t.Errorf("%s: %v, %v", stated, got, err)
		}
	}
	if _, err := azureAdapter(t, scmtest.NewAzure(t)).Visibility(context.Background()); err == nil {
		t.Error("a project that states no visibility reads as one that does")
	}
}

func TestAzurePostsNoCheck(t *testing.T) {
	stub := scmtest.NewAzure(t)
	host := azureAdapter(t, stub)
	if _, err := host.PostCheck(context.Background(), scm.CheckRun{}); !errors.Is(err, scm.ErrNoCheck) {
		t.Errorf("err = %v", err)
	}
	if err := host.UpdateCheck(context.Background(), 1, scm.CheckRun{}); !errors.Is(err, scm.ErrNoCheck) || len(stub.Requests) != 0 {
		t.Errorf("err = %v, requests = %v", err, stub.Requests)
	}
}

func TestNewAzureRefusesWhatCannotBeAsked(t *testing.T) {
	const id = "3411ebc1-d5aa-464f-9615-0b527bc66719"
	for name, options := range map[string]scm.AzureOptions{
		"no project":       {Collection: "https://dev.azure.com/fabrikam", Repository: id, Client: &http.Client{}},
		"a slash, encoded": {Collection: "https://dev.azure.com/fabrikam", Project: "shop%2F..", Repository: id, Client: &http.Client{}},
		"a query":          {Collection: "https://dev.azure.com/fabrikam", Project: id, Repository: "widgets?x=1", Client: &http.Client{}},
		"a path for an id": {Collection: "https://dev.azure.com/fabrikam", Project: id, Repository: "../" + id, Client: &http.Client{}},
		"a plain address":  {Collection: "http://devops.example.com/tfs", Project: id, Repository: id, Client: &http.Client{}},
		"no address":       {Project: id, Repository: id, Client: &http.Client{}},
		"no client":        {Collection: "https://dev.azure.com/fabrikam", Project: id, Repository: id},
	} {
		if _, err := scm.NewAzure(options); err == nil {
			t.Errorf("%s was taken", name)
		}
	}
}

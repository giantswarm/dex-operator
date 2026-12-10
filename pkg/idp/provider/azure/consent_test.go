package azure

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/giantswarm/dex-operator/pkg/idp/provider"

	"github.com/go-logr/logr"
	"github.com/go-logr/logr/funcr"
	absauth "github.com/microsoft/kiota-abstractions-go/authentication"
)

const (
	testAppName  = "dex-operator-test-mc"
	testAppID    = "11111111-2222-3333-4444-555555555555"
	testObjectID = "obj-1"
	testRoleID   = "1bfefb4e-e0b5-418b-a88f-73c46d2cc8e9"
)

// fakeGraph serves the Graph calls GetCredentialsForAuthenticatedApp makes for
// an existing app. The service principal appears after consentAfter lookups;
// a negative value means consent is never granted.
type fakeGraph struct {
	mu           sync.Mutex
	consentAfter int
	spLookups    int
}

func (f *fakeGraph) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	app := fmt.Sprintf(`{"id":%q,"appId":%q,"displayName":%q,"requiredResourceAccess":[{"resourceAppId":"00000003-0000-0000-c000-000000000000","resourceAccess":[{"id":%q,"type":"Role"}]}]}`,
		testObjectID, testAppID, testAppName, testRoleID)
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/applications":
		_, _ = fmt.Fprintf(w, `{"@odata.count":1,"value":[%s]}`, app)
	case r.Method == http.MethodGet && r.URL.Path == "/applications/"+testObjectID:
		_, _ = fmt.Fprint(w, app)
	case r.Method == http.MethodPost && r.URL.Path == "/applications/"+testObjectID+"/addPassword":
		_, _ = fmt.Fprintf(w, `{"keyId":"99999999-0000-0000-0000-000000000000","displayName":%q,"secretText":"secret","endDateTime":"2030-01-01T00:00:00Z"}`, testAppName)
	case r.Method == http.MethodGet && r.URL.Path == "/servicePrincipals":
		f.mu.Lock()
		f.spLookups++
		granted := f.consentAfter >= 0 && f.spLookups > f.consentAfter
		f.mu.Unlock()
		if granted {
			_, _ = fmt.Fprint(w, `{"value":[{"id":"sp-1"}]}`)
		} else {
			_, _ = fmt.Fprint(w, `{"value":[]}`)
		}
	case r.Method == http.MethodGet && r.URL.Path == "/servicePrincipals/sp-1/appRoleAssignments":
		_, _ = fmt.Fprintf(w, `{"value":[{"appRoleId":%q}]}`, testRoleID)
	default:
		http.Error(w, `{"error":{"code":"NotFound","message":"unexpected request"}}`, http.StatusNotFound)
	}
}

type logSink struct {
	mu    sync.Mutex
	lines []string
}

func (l *logSink) logger() logr.Logger {
	return funcr.New(func(_, args string) {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.lines = append(l.lines, args)
	}, funcr.Options{})
}

func (l *logSink) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}

func newTestAzure(t *testing.T, graph *fakeGraph, log logr.Logger) *Azure {
	t.Helper()
	server := httptest.NewServer(graph)
	t.Cleanup(server.Close)
	client, err := newGraphClient(&absauth.AnonymousAuthenticationProvider{}, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return &Azure{Client: client, Log: log, TenantID: "tenant", Type: ProviderConnectorType, Owner: "giantswarm"}
}

func stubConsentWait(t *testing.T, timeout time.Duration) *[]string {
	t.Helper()
	oldTimeout, oldInterval, oldOpen := adminConsentTimeout, adminConsentPollInterval, openBrowser
	t.Cleanup(func() {
		adminConsentTimeout, adminConsentPollInterval, openBrowser = oldTimeout, oldInterval, oldOpen
	})
	adminConsentTimeout = timeout
	adminConsentPollInterval = time.Millisecond
	var opened []string
	openBrowser = func(u string) error {
		opened = append(opened, u)
		return nil
	}
	return &opened
}

func TestGetCredentialsForExistingApp(t *testing.T) {
	portalURL := getAppPermissionsPortalURL(testAppID)
	consentURL := getAdminConsentUrl("tenant", testAppID)

	tests := []struct {
		name         string
		consentAfter int
		timeout      time.Duration
		wantErr      bool
		wantBrowser  bool
	}{
		{name: "consent already granted", consentAfter: 0, timeout: time.Minute},
		{name: "consent granted while waiting", consentAfter: 3, timeout: time.Minute, wantBrowser: true},
		{name: "consent never granted", consentAfter: -1, timeout: 50 * time.Millisecond, wantErr: true, wantBrowser: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opened := stubConsentWait(t, tc.timeout)
			logs := &logSink{}
			a := newTestAzure(t, &fakeGraph{consentAfter: tc.consentAfter}, logs.logger())

			creds, err := a.GetCredentialsForAuthenticatedApp(provider.AppConfig{Name: testAppName, SecretValidityMonths: 6})
			if tc.wantErr {
				if !IsAdminConsentMissing(err) {
					t.Fatalf("err = %v, want adminConsentMissingError", err)
				}
				if !strings.Contains(err.Error(), portalURL) {
					t.Errorf("error does not link the portal: %v", err)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				if creds[ClientIDKey] != testAppID || creds[ClientSecretKey] != "secret" {
					t.Errorf("credentials = %v", creds)
				}
			}

			if tc.wantBrowser {
				if len(*opened) != 1 || (*opened)[0] != consentURL {
					t.Errorf("opened %v, want [%s]", *opened, consentURL)
				}
				for _, want := range []string{consentURL, portalURL, "Waiting up to"} {
					if !strings.Contains(logs.String(), want) {
						t.Errorf("logs lack %q:\n%s", want, logs)
					}
				}
			} else if len(*opened) != 0 || strings.Contains(logs.String(), "Waiting up to") {
				t.Errorf("asked for consent although it was granted: opened %v, logs:\n%s", *opened, logs)
			}
		})
	}
}

func TestGetAdminConsentHint(t *testing.T) {
	got := getAdminConsentHint(testAppName, testAppID)
	want := "https://portal.azure.com/#view/Microsoft_AAD_RegisteredApps/ApplicationMenuBlade/~/CallAnAPI/appId/" + testAppID
	if !strings.Contains(got, want) {
		t.Errorf("hint %q lacks %q", got, want)
	}
	if got := getAdminConsentHint(testAppName, ""); !strings.Contains(got, "App registrations > "+testAppName) {
		t.Errorf("hint without app ID %q lacks the portal path", got)
	}
}

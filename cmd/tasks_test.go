package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt"
	"github.com/spf13/pflag"
	"github.com/uselagoon/lagoon-cli/internal/config"
	"github.com/uselagoon/lagoon-cli/pkg/app"
)

// graphqlRequest is one request the CLI sent to the fake Lagoon API.
type graphqlRequest struct {
	Query     string                     `json:"query"`
	Variables map[string]json.RawMessage `json:"variables"`
}

// wireArgumentValue is the argument value shape the Lagoon API expects, written out here
// independently of the CLI's own type so the tests check the wire format.
type wireArgumentValue struct {
	Name  string `json:"advancedTaskDefinitionArgumentName"`
	Value string `json:"value"`
}

// fakeLagoonAPI answers the queries `lagoon run invoke` makes and records every request.
type fakeLagoonAPI struct {
	t *testing.T
	// invokeResponse is the raw JSON response to the invokeRegisteredTask mutation.
	invokeResponse string
	// projectError and environmentError, when set, make that lookup return a GraphQL error.
	projectError     string
	environmentError string

	mu       sync.Mutex
	requests []graphqlRequest
}

const (
	fakeProjectID     = 18
	fakeEnvironmentID = 42
	fakeTaskID        = 7
	fakeTaskName      = "run migrations"
)

func (f *fakeLagoonAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req graphqlRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		f.t.Errorf("fake API: decoding request: %v", err)
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	f.mu.Lock()
	f.requests = append(f.requests, req)
	f.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	switch {
	case strings.Contains(req.Query, "projectByName") && f.projectError != "":
		fmt.Fprintf(w, `{"data":{"projectByName":null},"errors":[{"message":%q}]}`, f.projectError)
	case strings.Contains(req.Query, "projectByName"):
		fmt.Fprintf(w, `{"data":{"projectByName":{"id":%d,"name":"example"}}}`, fakeProjectID)
	case strings.Contains(req.Query, "environmentByName") && f.environmentError != "":
		fmt.Fprintf(w, `{"data":{"environmentByName":null},"errors":[{"message":%q}]}`, f.environmentError)
	case strings.Contains(req.Query, "environmentByName"):
		// the environment lookup must carry the project ID returned by the project lookup above,
		// so a test would catch the CLI threading the wrong project through to GetAdvancedTasksByEnvironment
		assertJSONVariable(f.t, req, "project", fakeProjectID)
		fmt.Fprintf(w, `{"data":{"environmentByName":{"id":%d,"advancedTasks":[`+
			`{"id":3,"name":"clear cache","description":"another task"},`+
			`{"id":%d,"name":%q,"description":"runs the migrations"}]}}}`,
			fakeEnvironmentID, fakeTaskID, fakeTaskName)
	case strings.Contains(req.Query, "invokeRegisteredTask"):
		fmt.Fprint(w, f.invokeResponse)
	default:
		f.t.Errorf("fake API: unexpected query: %s", req.Query)
		fmt.Fprint(w, `{"errors":[{"message":"unexpected query"}]}`)
	}
}

// invokeRequests returns the invokeRegisteredTask mutations the CLI sent.
func (f *fakeLagoonAPI) invokeRequests() []graphqlRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	var invokes []graphqlRequest
	for _, r := range f.requests {
		if strings.Contains(r.Query, "invokeRegisteredTask") {
			invokes = append(invokes, r)
		}
	}
	return invokes
}

func (f *fakeLagoonAPI) requestCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

// writeTestConfig writes a CLI config with a single "test" context pointing at graphqlURL,
// holding a token that is valid for an hour so the CLI doesn't try to log in.
func writeTestConfig(t *testing.T, graphqlURL string) string {
	t.Helper()
	// VerifyTokenExpiry doesn't check the signature, only the expiry, so any key will do
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString([]byte("test-only-signing-key"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := fmt.Sprintf(`current: test
default: test
lagoons:
  test:
    graphql: %s
    hostname: ssh.example.com
    port: "22"
    token: %s
    version: v2.20.0
updatecheckdisable: true
`, graphqlURL, token)
	path := filepath.Join(t.TempDir(), "lagoon.yml")
	if err := os.WriteFile(path, []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

// resetFlags puts every flag of cmd back to its default, so one test's flags don't leak into the next.
// Cobra keeps flag values between Execute calls, and a StringArray flag would otherwise append.
func resetFlags(t *testing.T, flags *pflag.FlagSet) {
	t.Helper()
	flags.VisitAll(func(f *pflag.Flag) {
		if sv, ok := f.Value.(pflag.SliceValue); ok {
			if err := sv.Replace([]string{}); err != nil {
				t.Fatal(err)
			}
		} else if err := f.Value.Set(f.DefValue); err != nil {
			t.Fatal(err)
		}
		f.Changed = false
	})
}

// resetCLIState clears the package-level state that the root command and its flags write to.
func resetCLIState(t *testing.T) {
	t.Helper()
	resetFlags(t, rootCmd.PersistentFlags())
	resetFlags(t, invokeDefinedTask.Flags())
	cmdProjectName = ""
	cmdProjectEnvironment = ""
	lagoonCLIConfig = config.Config{}
	// initConfig leaves these set (to a since-deleted temp dir); restore their package defaults so a
	// later test running rootCmd without --config-file can't be steered at a stale path.
	configFilePath = ""
	configName = ".lagoon"
	configExtension = ".yml"
	userPath = ""
	cmdProject = app.LagoonProject{}
	outputOptions.Error = ""
	outputOptions.Debug = false
	rootCmd.SetArgs(nil)
	rootCmd.SetOut(nil)
	rootCmd.SetErr(nil)
}

// runInvoke runs `lagoon run invoke` with args against api and returns what it printed.
// These tests share the CLI's package-level state, so they must not run in parallel.
func runInvoke(t *testing.T, api *fakeLagoonAPI, args ...string) (string, error) {
	t.Helper()
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	configPath := writeTestConfig(t, server.URL)

	resetCLIState(t)
	t.Cleanup(func() { resetCLIState(t) })

	var stdout, stderr bytes.Buffer
	rootCmd.SetOut(&stdout)
	rootCmd.SetErr(&stderr)
	rootCmd.SetArgs(append([]string{
		"run", "invoke",
		"--config-file", configPath,
		"--lagoon", "test",
		"--skip-update-check",
	}, args...))
	err := rootCmd.Execute()
	return stdout.String(), err
}

const successfulInvoke = `{"data":{"invokeRegisteredTask":{"id":99,"name":"run migrations","status":"active"}}}`

func TestInvokeTask(t *testing.T) {
	tests := []struct {
		name           string
		args           []string
		invokeResponse string
		// wantArguments is the argumentValues the invoke mutation must carry;
		// nil means the mutation must not send argumentValues at all.
		wantArguments []wireArgumentValue
		wantOutput    []string
	}{
		{
			name:           "without arguments uses the mutation without argumentValues",
			args:           []string{"-p", "example", "-e", "main", "-N", fakeTaskName},
			invokeResponse: successfulInvoke,
			wantArguments:  nil,
			wantOutput:     []string{"success", "id: 99", "name: run migrations", "status: active"},
		},
		{
			name:           "one argument",
			args:           []string{"-p", "example", "-e", "main", "-N", fakeTaskName, "--argument", "STEPS=5"},
			invokeResponse: successfulInvoke,
			wantArguments:  []wireArgumentValue{{Name: "STEPS", Value: "5"}},
			wantOutput:     []string{"success", "id: 99", "name: run migrations", "status: active"},
		},
		{
			name: "several arguments arrive in order, with equals signs, commas and empty values intact",
			args: []string{"-p", "example", "-e", "main", "-N", fakeTaskName,
				"--argument", "TOKEN=abc==",
				"--argument", "LIST=a,b,c",
				"--argument=OPTIONAL=",
				"--argument", "MESSAGE=hello world",
			},
			invokeResponse: successfulInvoke,
			wantArguments: []wireArgumentValue{
				{Name: "TOKEN", Value: "abc=="},
				{Name: "LIST", Value: "a,b,c"},
				{Name: "OPTIONAL", Value: ""},
				{Name: "MESSAGE", Value: "hello world"},
			},
			wantOutput: []string{"success", "id: 99"},
		},
		{
			name: "JSON output",
			args: []string{"-p", "example", "-e", "main", "-N", fakeTaskName,
				"--argument", "STEPS=5", "--output-json"},
			invokeResponse: successfulInvoke,
			wantArguments:  []wireArgumentValue{{Name: "STEPS", Value: "5"}},
			wantOutput:     []string{`{"data":{"id":99,"name":"run migrations","status":"active"},"result":"success"}`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := &fakeLagoonAPI{t: t, invokeResponse: tt.invokeResponse}
			out, err := runInvoke(t, api, tt.args...)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			invokes := api.invokeRequests()
			if len(invokes) != 1 {
				t.Fatalf("got %d invoke mutations, want 1", len(invokes))
			}
			invoke := invokes[0]
			assertJSONVariable(t, invoke, "environment", fakeEnvironmentID)
			assertJSONVariable(t, invoke, "advancedTaskDefinition", fakeTaskID)

			rawArguments, sent := invoke.Variables["argumentValues"]
			if tt.wantArguments == nil {
				if sent || strings.Contains(invoke.Query, "argumentValues") {
					t.Errorf("argumentValues was sent without --argument: query %q, variable %s", invoke.Query, rawArguments)
				}
			} else {
				if !sent {
					t.Fatalf("argumentValues was not sent; variables: %v", invoke.Variables)
				}
				var got []wireArgumentValue
				if err := json.Unmarshal(rawArguments, &got); err != nil {
					t.Fatalf("decoding argumentValues %s: %v", rawArguments, err)
				}
				if !reflect.DeepEqual(got, tt.wantArguments) {
					t.Errorf("argumentValues = %+v, want %+v", got, tt.wantArguments)
				}
			}

			for _, want := range tt.wantOutput {
				if !strings.Contains(out, want) {
					t.Errorf("output %q does not contain %q", out, want)
				}
			}
		})
	}
}

func TestInvokeTaskErrors(t *testing.T) {
	tests := []struct {
		name             string
		args             []string
		invokeResponse   string
		projectError     string
		environmentError string
		wantErr          string
		// wantNoRequests means the CLI must fail before contacting the API at all.
		wantNoRequests bool
		// wantInvoked says whether an invoke mutation should have been sent.
		wantInvoked bool
	}{
		{
			name:           "missing task name",
			args:           []string{"-p", "example", "-e", "main"},
			wantErr:        "missing argument: Task name is not defined",
			wantNoRequests: true,
		},
		{
			name:           "malformed argument",
			args:           []string{"-p", "example", "-e", "main", "-N", fakeTaskName, "--argument", "STEPS"},
			wantErr:        `malformed --argument #1: expected NAME=VALUE`,
			wantNoRequests: true,
		},
		{
			name:           "argument given twice",
			args:           []string{"-p", "example", "-e", "main", "-N", fakeTaskName, "--argument", "STEPS=1", "--argument", "STEPS=2"},
			wantErr:        `task argument "STEPS" is given more than once`,
			wantNoRequests: true,
		},
		{
			name:        "unknown task name is not invoked",
			args:        []string{"-p", "example", "-e", "main", "-N", "no such task"},
			wantErr:     `no task named "no such task" on environment "main" of project "example"`,
			wantInvoked: false,
		},
		{
			name:        "unknown task name with arguments is not invoked",
			args:        []string{"-p", "example", "-e", "main", "-N", "no such task", "--argument", "STEPS=5"},
			wantErr:     `no task named "no such task"`,
			wantInvoked: false,
		},
		{
			name:         "project lookup error is passed on",
			args:         []string{"-p", "missing", "-e", "main", "-N", fakeTaskName, "--argument", "STEPS=5"},
			projectError: "Project not found",
			wantErr:      "Project not found",
			wantInvoked:  false,
		},
		{
			name:             "environment lookup error is passed on",
			args:             []string{"-p", "example", "-e", "missing", "-N", fakeTaskName, "--argument", "STEPS=5"},
			environmentError: "Environment not found",
			wantErr:          "Environment not found",
			wantInvoked:      false,
		},
		{
			name:           "API error is passed on",
			args:           []string{"-p", "example", "-e", "main", "-N", fakeTaskName, "--argument", "NOPE=1"},
			invokeResponse: `{"data":{"invokeRegisteredTask":null},"errors":[{"message":"Cannot find argument type named NOPE"}]}`,
			wantErr:        "Cannot find argument type named NOPE",
			wantInvoked:    true,
		},
		{
			name:           "API error without arguments is passed on",
			args:           []string{"-p", "example", "-e", "main", "-N", fakeTaskName},
			invokeResponse: `{"data":{"invokeRegisteredTask":null},"errors":[{"message":"Unauthorized"}]}`,
			wantErr:        "Unauthorized",
			wantInvoked:    true,
		},
		{
			name:           "empty invoke response with arguments",
			args:           []string{"-p", "example", "-e", "main", "-N", fakeTaskName, "--argument", "STEPS=5"},
			invokeResponse: `{"data":{"invokeRegisteredTask":null}}`,
			wantErr:        "unable to determine status of task",
			wantInvoked:    true,
		},
		{
			// without arguments machinery returns a zero-valued task and no error; the CLI must still
			// report a problem rather than printing "success" with id 0
			name:           "empty invoke response without arguments",
			args:           []string{"-p", "example", "-e", "main", "-N", fakeTaskName},
			invokeResponse: `{"data":{"invokeRegisteredTask":null}}`,
			wantErr:        "unable to determine status of task",
			wantInvoked:    true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := &fakeLagoonAPI{
				t:                t,
				invokeResponse:   tt.invokeResponse,
				projectError:     tt.projectError,
				environmentError: tt.environmentError,
			}
			_, err := runInvoke(t, api, tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v, want it to contain %q", err, tt.wantErr)
			}
			if tt.wantNoRequests && api.requestCount() != 0 {
				t.Errorf("sent %d requests, want none", api.requestCount())
			}
			if invoked := len(api.invokeRequests()) > 0; invoked != tt.wantInvoked {
				t.Errorf("invoke mutation sent = %v, want %v", invoked, tt.wantInvoked)
			}
		})
	}
}

// assertJSONVariable checks that a request variable holds the given number.
func assertJSONVariable(t *testing.T, req graphqlRequest, name string, want int) {
	t.Helper()
	raw, ok := req.Variables[name]
	if !ok {
		t.Errorf("variable %q not sent; variables: %v", name, req.Variables)
		return
	}
	var got int
	if err := json.Unmarshal(raw, &got); err != nil || got != want {
		t.Errorf("variable %q = %s, want %d", name, raw, want)
	}
}

package cmd

import (
	"crypto/sha1"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/uselagoon/machinery/api/schema"

	"github.com/guregu/null"
	"github.com/spf13/pflag"
)

var unsafeRegex = regexp.MustCompile(`[^0-9a-z-]`)

// makeSafe ensures that any string is dns safe
func makeSafe(in string) string {
	return unsafeRegex.ReplaceAllString(strings.ToLower(in), "$1-$2")
}

// convert a slice of strings to a set (as a map)
func sliceToMap(s []string) map[string]bool {
	m := map[string]bool{}
	for _, ss := range s {
		m[ss] = true
	}
	return m
}

// shortenEnvironment shortens the environment name down the same way that Lagoon does
func shortenEnvironment(project, environment string) string {
	overlength := 58 - len(project)
	if len(environment) > overlength {
		environment = fmt.Sprintf("%s-%s", environment[0:overlength-5], hashString(environment)[0:4])
	}
	return environment
}

// hashString get the hash of a given string.
func hashString(s string) string {
	h := sha1.New()
	h.Write([]byte(s))
	bs := h.Sum(nil)
	return fmt.Sprintf("%x", bs)
}

func flagStringNullValueOrNil(flags *pflag.FlagSet, flag string) (*null.String, error) {
	flagValue, err := flags.GetString(flag)
	if err != nil {
		return nil, err
	}
	changed := flags.Changed(flag)
	if changed && flagValue == "" {
		// if the flag is defined, and is empty value, return a `null` string
		return &null.String{}, nil
	} else if changed {
		// otherwise set the flag to be the value from the flag
		value := null.StringFrom(flagValue)
		return &value, nil
	}
	// if not defined, return nil
	return nil, nil
}

// buildVarsToMap is used to convert incoming build variable arguments into a structure consumable by the graphQL call
func buildVarsToMap(slice []string) ([]schema.EnvKeyValueInput, error) {
	result := []schema.EnvKeyValueInput{}

	for _, entry := range slice {
		// Split the entry by "="
		parts := strings.SplitN(entry, "=", 2)
		if len(parts) != 2 {
			return []schema.EnvKeyValueInput{}, errors.New("Malformed build variable entry (expects `KEY=VALUE`) got: " + entry)
		}

		// Trim spaces from key and value
		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])

		result = append(result, schema.EnvKeyValueInput{Name: key, Value: value})
	}

	return result, nil
}

// taskArgumentValue is one argument value passed to an advanced task when it is invoked.
// It matches the Lagoon API's AdvancedTaskDefinitionArgumentValueInput.
type taskArgumentValue struct {
	Name  string `json:"advancedTaskDefinitionArgumentName"`
	Value string `json:"value"`
}

// parseTaskArguments turns `NAME=VALUE` entries from the --argument flag into task argument values,
// in the order they were given. The name is trimmed of spaces. The value is everything after the
// first `=`, sent verbatim to the API: it may contain `=`, commas or spaces. A name given twice is
// an error rather than a silent overwrite.
//
// The CLI does not interpret the value; it is sent to the API verbatim. An empty value is passed
// through as an empty string (the argument's defaultValue is not applied on invoke). Error messages
// below name the offending argument by position, not by content, so a value that holds a secret is
// not echoed to the terminal.
func parseTaskArguments(entries []string) ([]taskArgumentValue, error) {
	values := []taskArgumentValue{}
	seen := map[string]bool{}
	for i, entry := range entries {
		name, value, found := strings.Cut(entry, "=")
		name = strings.TrimSpace(name)
		if !found || name == "" {
			return nil, fmt.Errorf("malformed --argument #%d: expected NAME=VALUE", i+1)
		}
		if seen[name] {
			return nil, fmt.Errorf("task argument %q is given more than once", name)
		}
		seen[name] = true
		values = append(values, taskArgumentValue{Name: name, Value: value})
	}
	return values, nil
}

// getEnvVarType determines if the user intends to manipulate an api env var
// for an organization, project, or environment.
func getEnvVarType(org string, project string, env string) (string, error) {
	switch {
	case org != "" && project == "" && env == "":
		return "organization", nil
	case org == "" && project != "" && env == "":
		return "project", nil
	case org == "" && project != "" && env != "":
		return "environment", nil
	}

	return "", fmt.Errorf("missing argument: Use either an organization name, a project name, or a project name and environment name")
}

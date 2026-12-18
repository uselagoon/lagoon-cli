package cmd

import (
	"reflect"
	"testing"

	"github.com/uselagoon/machinery/api/schema"

	"github.com/guregu/null"
	"github.com/spf13/pflag"
)

func Test_makeSafe(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "slash in name",
			in:   "Feature/Branch",
			want: "feature-branch",
		},
		{
			name: "noslash in name",
			in:   "Feature-Branch",
			want: "feature-branch",
		},
		{
			name: "space in name",
			in:   "My Project",
			want: "my-project",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := makeSafe(tt.in); got != tt.want {
				t.Errorf("makeSafe() go %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_hashString(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "generate hash",
			in:   "feature-branch",
			want: "011122006d017c21d1376add9f7f65b43555a455",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hashString(tt.in); got != tt.want {
				t.Errorf("hashString() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_shortenEnvironment(t *testing.T) {
	type args struct {
		project     string
		environment string
	}
	tests := []struct {
		name string
		args args
		want string
	}{
		{
			name: "really long environment name with slash and capitals",
			args: args{
				environment: makeSafe("Feature/Really-Exceedingly-Long-Environment-Name-For-A-Branch"),
				project:     "this-is-my-project",
			},
			want: "feature-really-exceedingly-long-env-dc8c",
		},
		{
			name: "short environment name",
			args: args{
				environment: makeSafe("Feature/Branch"),
				project:     "this-is-my-project",
			},
			want: "feature-branch",
		},
		{
			name: "short environment name",
			args: args{
				environment: makeSafe("release/1.2.3"),
				project:     "this-is-my-project",
			},
			want: "release-1-2-3",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shortenEnvironment(tt.args.project, tt.args.environment); got != tt.want {
				t.Errorf("shortenEnvironment() got %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_flagStringNullValueOrNil(t *testing.T) {
	type args struct {
		flags map[string]interface{}
		flag  string
	}
	tests := []struct {
		name    string
		args    args
		want    *null.String
		wantErr bool
	}{
		{
			name: "test1",
			args: args{
				flags: map[string]interface{}{
					"build-image": nil,
				},
				flag: "build-image",
			},
			want: nil,
		},
		{
			name: "test1",
			args: args{
				flags: map[string]interface{}{
					"build-image": "",
				},
				flag: "build-image",
			},
			want: &null.String{},
		},
		{
			name: "test1",
			args: args{
				flags: map[string]interface{}{
					"build-image": "buildimage",
				},
				flag: "build-image",
			},
			want: func() *null.String {
				l := null.StringFrom("buildimage")
				return &l
			}(),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			flags := &pflag.FlagSet{}
			for k, v := range tt.args.flags {
				flags.StringP(k, "", "", "")
				if v != nil {
					err := flags.Set(k, v.(string))
					if (err != nil) != tt.wantErr {
						t.Errorf("flagStringNullValueOrNil() error setting flags = %v, wantErr %v", err, tt.wantErr)
						return
					}
				}
			}
			got, err := flagStringNullValueOrNil(flags, tt.args.flag)
			if (err != nil) != tt.wantErr {
				t.Errorf("flagStringNullValueOrNil() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("flagStringNullValueOrNil() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_buildVarsToMap(t *testing.T) {
	type args struct {
		slice []string
	}
	tests := []struct {
		name    string
		args    args
		want    []schema.EnvKeyValueInput
		wantErr bool
	}{
		{
			name: "Empty case",
			args: args{
				slice: []string{},
			},
			want:    []schema.EnvKeyValueInput{},
			wantErr: false,
		},
		{
			name: "Valid simple case",
			args: args{
				slice: []string{
					"KEY1=VAL1",
				},
			},
			want: []schema.EnvKeyValueInput{
				{
					Name:  "KEY1",
					Value: "VAL1",
				},
			},
			wantErr: false,
		},
		{
			name: "Invalid Case - should fail",
			args: args{
				slice: []string{
					"FAILKEY",
				},
			},
			want:    []schema.EnvKeyValueInput{},
			wantErr: true,
		},
		{
			name: "Valid case - multiple entries",
			args: args{
				slice: []string{
					"KEY1=VAL1",
					"KEY2=VAL2",
				},
			},
			want: []schema.EnvKeyValueInput{
				{
					Name:  "KEY1",
					Value: "VAL1",
				},
				{
					Name:  "KEY2",
					Value: "VAL2",
				},
			},
			wantErr: false,
		},
		{
			name: "Valid complex parse case - multiple '=' in string",
			args: args{
				slice: []string{
					"KEY1=VAL1==",
				},
			},
			want: []schema.EnvKeyValueInput{
				{
					Name:  "KEY1",
					Value: "VAL1==",
				},
			},
			wantErr: false,
		},
		{
			name: "Valid case - entry with comma separated items",
			args: args{
				slice: []string{
					`KEY1=type:thistype,othertype:thisone`,
				},
			},
			want: []schema.EnvKeyValueInput{
				{
					Name:  "KEY1",
					Value: "type:thistype,othertype:thisone",
				},
			},
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := buildVarsToMap(tt.args.slice)
			if (err != nil) != tt.wantErr {
				t.Errorf("buildVarsToMap() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("buildVarsToMap() got = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_parseTaskArguments(t *testing.T) {
	tests := []struct {
		name    string
		entries []string
		want    []taskArgumentValue
		wantErr string
	}{
		{
			name:    "no arguments",
			entries: []string{},
			want:    []taskArgumentValue{},
		},
		{
			name:    "nil arguments",
			entries: nil,
			want:    []taskArgumentValue{},
		},
		{
			name:    "single argument",
			entries: []string{"KEY1=VALUE1"},
			want:    []taskArgumentValue{{Name: "KEY1", Value: "VALUE1"}},
		},
		{
			name:    "several arguments keep their order",
			entries: []string{"ZED=1", "ALPHA=2", "MIDDLE=3"},
			want: []taskArgumentValue{
				{Name: "ZED", Value: "1"},
				{Name: "ALPHA", Value: "2"},
				{Name: "MIDDLE", Value: "3"},
			},
		},
		{
			name:    "value containing equals signs",
			entries: []string{"TOKEN=abc==", "QUERY=a=b=c"},
			want: []taskArgumentValue{
				{Name: "TOKEN", Value: "abc=="},
				{Name: "QUERY", Value: "a=b=c"},
			},
		},
		{
			name:    "value containing commas",
			entries: []string{"LIST=a,b,c"},
			want:    []taskArgumentValue{{Name: "LIST", Value: "a,b,c"}},
		},
		{
			name:    "empty value is passed through verbatim (API does not substitute a default on invoke)",
			entries: []string{"OPTIONAL="},
			want:    []taskArgumentValue{{Name: "OPTIONAL", Value: ""}},
		},
		{
			name:    "spaces around the name are trimmed, the value is kept as given",
			entries: []string{" NAME = some value "},
			want:    []taskArgumentValue{{Name: "NAME", Value: " some value "}},
		},
		{
			name:    "missing equals sign names the position, not the content",
			entries: []string{"KEY1=VALUE1", "INVALID_ARGUMENT"},
			wantErr: `malformed --argument #2: expected NAME=VALUE`,
		},
		{
			name:    "malformed entry holding a secret is not echoed",
			entries: []string{"DB_PASSWORD:s3cret"},
			wantErr: `malformed --argument #1: expected NAME=VALUE`,
		},
		{
			name:    "empty name",
			entries: []string{"=value"},
			wantErr: `malformed --argument #1: expected NAME=VALUE`,
		},
		{
			name:    "blank name",
			entries: []string{"  =value"},
			wantErr: `malformed --argument #1: expected NAME=VALUE`,
		},
		{
			name:    "empty entry",
			entries: []string{""},
			wantErr: `malformed --argument #1: expected NAME=VALUE`,
		},
		{
			name:    "name given twice",
			entries: []string{"KEY=1", "OTHER=2", "KEY=3"},
			wantErr: `task argument "KEY" is given more than once`,
		},
		{
			name:    "name given twice once trimmed",
			entries: []string{"KEY=1", " KEY=2"},
			wantErr: `task argument "KEY" is given more than once`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseTaskArguments(tt.entries)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("parseTaskArguments() error = %v, want %q", err, tt.wantErr)
				}
				if got != nil {
					t.Errorf("parseTaskArguments() = %v, want nil on error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseTaskArguments() unexpected error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parseTaskArguments() = %v, want %v", got, tt.want)
			}
		})
	}
}

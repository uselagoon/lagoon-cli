## lagoon run invoke

Invoke a task registered against an environment

### Synopsis

Invoke a task registered against an environment
The following are supported methods to use
Direct:
 lagoon run invoke -p example -e main -N "advanced task name"

With arguments (repeat --argument for each one):
 lagoon run invoke -p example -e main -N "advanced task name" --argument NAME=VALUE --argument OTHER=VALUE

Argument values appear in your shell history and in --debug output, so avoid passing
secrets this way.


```
lagoon run invoke [flags]
```

### Options

```
      --argument stringArray   Argument to pass to the task, as NAME=VALUE (repeat the flag for each argument)
  -h, --help                   help for invoke
  -N, --name string            Name of the task that will be invoked
```

### Options inherited from parent commands

```
      --config-file string                Path to the config file to use (must be *.yml or *.yaml)
      --debug                             Enable debugging output (if supported)
  -e, --environment string                Specify an environment to use
      --force                             Force yes on prompts (if supported)
  -l, --lagoon string                     The Lagoon instance to interact with
      --no-header                         No header on table (if supported)
      --output-csv                        Output as CSV (if supported)
      --output-json                       Output as JSON (if supported)
      --pretty                            Make JSON pretty (if supported)
  -p, --project string                    Specify a project to use
      --skip-update-check                 Skip checking for updates
  -i, --ssh-key string                    Specify path to a specific SSH key to use for lagoon authentication
      --ssh-publickey string              Specify path to a specific SSH public key to use for lagoon authentication using ssh-agent.
                                          This will override any public key identities defined in configuration
      --strict-host-key-checking string   Similar to SSH StrictHostKeyChecking (accept-new, no, ignore) (default "accept-new")
  -v, --verbose                           Enable verbose output to stderr (if supported)
```

### SEE ALSO

* [lagoon run](lagoon_run.md)	 - Run a task against an environment


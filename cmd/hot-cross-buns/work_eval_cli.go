package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/gongahkia/hot-cross-buns/internal/cliagent"
)

const evalCLIKeyEnv = "HCB_EVAL_FIXTURE_API_KEY"

func activateEvalCLIFixtures() (func(), error) {
	previous, set := os.LookupEnv(evalCLIKeyEnv)
	if err := os.Setenv(evalCLIKeyEnv, "synthetic-worker-no-network"); err != nil {
		return nil, err
	}
	return func() {
		if set {
			_ = os.Setenv(evalCLIKeyEnv, previous)
		} else {
			_ = os.Unsetenv(evalCLIKeyEnv)
		}
	}, nil
}

func configuredEvalCLIWorkers(kinds []string) ([]cliagent.Config, error) {
	if len(kinds) == 0 {
		return nil, nil
	}
	settings, err := loadSettings()
	if err != nil {
		return nil, err
	}
	var workers []cliagent.Config
	for _, kind := range kinds {
		index := slices.IndexFunc(settings.ExternalAgents, func(config cliagent.Config) bool { return config.Kind == kind })
		if index < 0 {
			return nil, fmt.Errorf("CLI worker %q is not configured in this profile", kind)
		}
		worker := settings.ExternalAgents[index]
		worker.AllowEdits = false
		workers = append(workers, worker)
	}
	return workers, cliagent.ValidateAll(workers)
}

func fixtureEvalCLIWorkers(state string) ([]cliagent.Config, error) {
	root, err := filepath.EvalSymlinks(state)
	if err != nil {
		return nil, err
	}
	var workers []cliagent.Config
	for _, fixture := range []struct{ kind, program string }{{"codex", evalCodexWorker}, {"opencode", evalOpenCodeWorker}} {
		path := filepath.Join(root, "fixture-"+fixture.kind)
		if err := os.WriteFile(path, []byte(fixture.program), 0700); err != nil {
			return nil, err
		}
		workers = append(workers, cliagent.Config{Kind: fixture.kind, Executable: path, APIKeyEnv: evalCLIKeyEnv, TimeoutSeconds: 10})
	}
	return workers, nil
}

const evalWorkerRead = `IFS= read -r token < review-token.txt
case "$token" in ''|*[!A-Z0-9-]*) exit 2;; esac
`

const evalOpenCodeWorker = `#!/bin/sh
set -eu
` + evalWorkerRead + `printf '{"type":"text","part":{"text":"Reviewed fixture token %s"}}\n' "$token"
printf '{"type":"step_finish","part":{"reason":"stop"}}\n'
`

const evalCodexWorker = `#!/bin/sh
set -eu
while IFS= read -r request; do
  id=$(printf '%s' "$request" | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')
  case "$request" in
    *'"method":"initialize"'*) printf '{"id":"%s","result":{}}\n' "$id" ;;
    *'"method":"thread/start"'*) printf '{"id":"%s","result":{"thread":{"id":"routing-fixture"}}}\n' "$id" ;;
    *'"method":"turn/start"'*)
      ` + evalWorkerRead + `
      printf '{"id":"%s","result":{"turn":{"id":"fixture-turn"}}}\n' "$id"
      printf '{"method":"item/completed","params":{"threadId":"routing-fixture","turnId":"fixture-turn","item":{"type":"agentMessage","text":"Reviewed fixture token %s"}}}\n' "$token"
      printf '{"method":"turn/completed","params":{"threadId":"routing-fixture","turn":{"id":"fixture-turn","status":"completed"}}}\n' ;;
  esac
done
`

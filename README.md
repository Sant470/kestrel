# kestrel

A multi-agent system: give it a goal, it plans the work as a DAG of subtasks, then
a supervisor executes the DAG by handing each subtask to an execution engine that
fits it, and condenses the results into one short answer. Run it from the command
line, or as a web page that draws the plan and colours each task as it finishes.

In the real setup each engine would be a machine with its own capability profile.
Here they are local engines, one per capability:

| Capability | Engine | Model | Tools |
|---|---|---|---|
| `research` | ReAct agent: finds facts on the web | `worker_model` (must support tool calling) | Tavily `web_search` |
| `analyse` | reasons over its dependencies' results | `model` | none |

## Workflow

```
                  goal
                    |
   ---------------- | ----------------  1. PLAN  (reflection pattern)
  |                 v                 |
  |   planner drafts / revises DAG <--+-- feedback --+
  |                 |                 |              |
  |   validate (ids, deps, cycles) ---+-- invalid ---+
  |                 |                 |              |
  |   critic reviews the DAG ---------+-- changes ---+
  |                 | approved, or max_iterations    |
   ---------------- | ----------------
                    v
   ---------------- | ----------------  2. EXECUTE  (supervisor pattern)
  |   supervisor turns the DAG into   |
  |   an Eino workflow and runs it    |
  |                                   |
  |   for each task, when its deps    |
  |   are done:                       |
  |     engine for its capability     |
  |       -> result                   |
  |     judge checks the result <-----+-- not accepted: retry with
  |                 |                 |   feedback, up to max_attempts
  |                 v                 |
  |     result goes to the tasks      |
  |     that depend on it             |
  |                 v                 |
  |   answer step condenses every     |
  |   result into one short answer    |
   ---------------- | ----------------
                    v
               final answer
```

## The DAG

Each node lists in `depends_on` the nodes whose results it needs, the same shape
as Argo Workflows or Docker Compose. The DAG is printed as YAML:

```yaml
nodes:
  - id: competitors
    title: Research competitors
    description: ...
    capability: research
    depends_on: []
  - id: pricing
    title: Research pricing models
    description: ...
    capability: research
    depends_on: []
  - id: positioning
    title: Decide positioning
    description: ...
    capability: analyse
    depends_on: [competitors, pricing]
```

## How the DAG gets executed

The supervisor (`internal/supervisor`) builds an Eino `compose.Workflow` from the DAG:

- every node becomes a workflow node, and each `depends_on` entry becomes an edge
  that also carries the dependency's result into the node
- nodes with no dependencies hang off the workflow's start, and every node's result
  goes to a final `answer` node, which writes one short answer to the goal
- Eino starts a node once all of its predecessors have finished, so nodes with no
  path between them run in parallel

For the example above, `competitors` and `pricing` run at the same time on the
research engine, and `positioning` starts when both are done, with both results in
its input.

Inside each node the supervisor runs a small reflection loop: the engine does the
task, a judge (an LLM) accepts the result or returns feedback, and the engine
retries with that feedback, up to `max_attempts`. If the judge never accepts, the
last result is passed on and the run logs it.

## Run

Requires Go 1.24+.

```bash
make setup                      # creates config.yaml from config.example.yaml (git-ignored)
# put your OpenAI and Tavily keys in config.yaml, or export OPENAI_API_KEY and TAVILY_API_KEY
go run ./cmd/kestrel "launch a landing page for a new product"
go run ./cmd/kestrel serve      # web page on http://localhost:8080
make test
```

When the workflow is compiled it is logged as a Mermaid flowchart; paste it into
<https://mermaid.live> to see it. The web page draws it for you.

## Web page

`kestrel serve` serves one page: type a goal, then watch
- the agents (planner, critic, research and analyse engines, judge, answer writer):
  which are working right now, on which tasks, and how often each was called
- the plan diagram: each task turns yellow while its engine works, purple while the
  judge checks it, red when the judge asks for rework, green when done
- the run log, and the final answer.

Anyone with the URL can use it, on your API keys, so it limits spending:

- one goal runs at a time; others are told to try again in a few minutes
- at most `max_runs_per_day` runs per day (UTC), and goals of at most 500 characters
- at most `max_searches` Tavily searches per task attempt
- closing the page stops its run

The limits are kept in memory, so they reset when the server restarts.

## Config

`config.yaml`, loaded by `config.GetAppConfig`:

```yaml
openai:
  api_key: ""
  base_url: https://api.openai.com/v1
  model: gpt-4o-mini          # analyse engine, judge, final answer
  planner_model: gpt-5.4      # planner and critic, at temperature 0
  worker_model: gpt-4o-mini   # research engine; must support tool calling
tavily:
  api_key: ""
max_iterations: 3             # planner/critic rounds
max_attempts: 2               # tries per task
max_searches: 3               # Tavily searches per task attempt
max_runs_per_day: 20          # web page only
port: "8080"                  # web page only
```

Any key can come from the environment instead: upper case, `.` replaced by `_`
(`OPENAI_API_KEY`, `OPENAI_WORKER_MODEL`, `TAVILY_API_KEY`, `MAX_ATTEMPTS`, `PORT`,
...). The environment wins. Without a `config.yaml`, as in the Docker image,
everything comes from the environment.

## Deploy

`.github/workflows/deploy.yml` checks every push and pull request (vet, build,
test). On a push to `main` it also builds the Docker image and deploys it to
Google Cloud Run as a public URL. The OpenAI and Tavily keys live in Google Secret
Manager; GitHub signs in to Google with Workload Identity Federation, so no
Google key is stored in GitHub either.

Use your own OpenAI key here, not a course or shared one: anyone with the URL
spends it. Set a monthly budget in the OpenAI dashboard as a backstop.

One-time setup, with the [gcloud CLI](https://cloud.google.com/sdk/docs/install)
and a Google Cloud project with billing turned on:

```bash
PROJECT_ID=your-project-id
REGION=europe-west1
REPO=your-github-user/kestrel        # the GitHub repository

gcloud config set project $PROJECT_ID
PROJECT_NUMBER=$(gcloud projects describe $PROJECT_ID --format='value(projectNumber)')
gcloud services enable run.googleapis.com artifactregistry.googleapis.com \
  secretmanager.googleapis.com iamcredentials.googleapis.com

# where the images go
gcloud artifacts repositories create kestrel --repository-format=docker --location=$REGION

# the keys: type each one when asked (not shown, not kept in shell history)
read -rsp "OpenAI key: " K && printf %s "$K" | gcloud secrets create openai-api-key --data-file=- ; unset K
read -rsp "Tavily key: " K && printf %s "$K" | gcloud secrets create tavily-api-key --data-file=- ; unset K
for s in openai-api-key tavily-api-key; do
  gcloud secrets add-iam-policy-binding $s --role=roles/secretmanager.secretAccessor \
    --member=serviceAccount:$PROJECT_NUMBER-compute@developer.gserviceaccount.com
done

# the account GitHub deploys as
gcloud iam service-accounts create github-deployer
SA=github-deployer@$PROJECT_ID.iam.gserviceaccount.com
for role in roles/run.admin roles/artifactregistry.writer roles/iam.serviceAccountUser; do
  gcloud projects add-iam-policy-binding $PROJECT_ID --member=serviceAccount:$SA --role=$role
done

# let this repository, and only it, act as that account
gcloud iam workload-identity-pools create github --location=global
gcloud iam workload-identity-pools providers create-oidc github --location=global \
  --workload-identity-pool=github --issuer-uri=https://token.actions.githubusercontent.com \
  --attribute-mapping=google.subject=assertion.sub,attribute.repository=assertion.repository \
  --attribute-condition="assertion.repository=='$REPO'"
gcloud iam service-accounts add-iam-policy-binding $SA --role=roles/iam.workloadIdentityUser \
  --member="principalSet://iam.googleapis.com/projects/$PROJECT_NUMBER/locations/global/workloadIdentityPools/github/attribute.repository/$REPO"

# tell the workflow where to deploy (repository variables, not secrets)
gh variable set GCP_PROJECT_ID --repo $REPO --body $PROJECT_ID
gh variable set GCP_REGION --repo $REPO --body $REGION
gh variable set GCP_SERVICE_ACCOUNT --repo $REPO --body $SA
gh variable set GCP_WIF_PROVIDER --repo $REPO \
  --body projects/$PROJECT_NUMBER/locations/global/workloadIdentityPools/github/providers/github
```

Then push to `main`. The workflow's last step prints the URL. Models and limits
for the deployed app are set in the workflow's `env_vars`. To change a key, add a
new version of its secret (the same `read ... | gcloud secrets versions add
openai-api-key --data-file=-` pattern) and redeploy.

To try the image locally: `docker build -t kestrel . && docker run -p 8080:8080
-e OPENAI_API_KEY=... -e TAVILY_API_KEY=... -e OPENAI_MODEL=... -e OPENAI_WORKER_MODEL=...
kestrel`.

## Layout

```
cmd/kestrel/        entry point: goal in, answer out; "serve" runs the web page
.github/workflows/  check every push; deploy main to Cloud Run
config/             config.yaml + env (viper)
internal/
  planner/          planner + critic reflection loop, DAG validation
  supervisor/       runs the DAG as an Eino workflow, judge + retries per task
  engine/           execution engines: research (ReAct + web search), analyse
  tools/            Tavily web search tool
  agent/            structured JSON output from a chat model
  llm/              OpenAI chat models, and a scripted fake for tests
```
